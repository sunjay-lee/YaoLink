package cn.yaolink.lan;

import java.io.*;
import java.net.*;
import java.security.*;
import java.security.cert.CertificateException;
import java.security.cert.X509Certificate;
import java.util.Locale;
import javax.net.ssl.*;

// No global trust-store changes. Only the QR-bound computer, with normal HTTPS hostname validation.
final class SecureLink {
  final String host, pin;
  final SSLSocketFactory sockets;

  static String hex(byte[] b) {
    StringBuilder s = new StringBuilder();
    for (byte v : b) s.append(String.format(Locale.ROOT, "%02x", v & 255));
    return s.toString();
  }

  static String fingerprint(X509Certificate c) throws GeneralSecurityException {
    return hex(MessageDigest.getInstance("SHA-256").digest(c.getPublicKey().getEncoded()));
  }

  // Translate the exception chain locally. Never forward raw provider logs or
  // invitation payloads to the UI. The issue code identifies the failing stage.
  static String tlsIssue(Throwable failure) {
    boolean tls = false, cert = false, key = false;
    Throwable t = failure;
    for (int i = 0; t != null && i < 16; i++, t = t.getCause()) {
      String m = String.valueOf(t.getMessage()).toLowerCase(Locale.ROOT);
      if (t instanceof SSLException) tls = true;
      if (t instanceof java.security.cert.CertificateExpiredException
          || t instanceof java.security.cert.CertificateNotYetValidException)
        return "T02 · 电脑证书时间无效，请核对两端的系统日期和时间";
      if (t instanceof CertificateException) {
        cert = true;
        if (m.contains("电脑密钥不匹配")) return "T01 · 电脑身份不匹配，请核对电脑后重新扫码";
        if (m.contains("ip 地址不匹配")) return "T03 · 电脑证书与 IP 不符，请检查网卡并刷新配对码";
      }
      if (t instanceof SSLPeerUnverifiedException) cert = true;
      if (t instanceof InvalidKeyException
          || t instanceof KeyStoreException
          || t instanceof SignatureException
          || m.contains("private key")
          || m.contains("private_key")
          || m.contains("keystore")
          || m.contains("signature failed")
          || m.contains("signature_failed")
          || m.contains("no suitable signature")
          || m.contains("certificate_required")) key = true;
    }
    if (cert) return "T04 · 未通过电脑证书校验，请在本人电脑重新生成配对码";
    if (key) return "K02 · 手机未能完成身份签名，请用新版 App 重新扫码";
    if (tls) return "T05 · 加密握手未完成，请检查两端版本和网络代理，再重新扫码";
    return null;
  }

  SecureLink(String ip, String fingerprint, PrivateKey key, X509Certificate leaf) throws Exception {
    if (!ip.matches("[0-9]{1,3}(\\.[0-9]{1,3}){3}")
        || !InetAddress.getByName(ip).isSiteLocalAddress()
        || !InetAddress.getByName(ip).getHostAddress().equals(ip)
        || !fingerprint.matches("[a-f0-9]{64}")) throw new IOException("地址格式错误");
    host = ip;
    pin = fingerprint;
    X509KeyManager km =
        new X509ExtendedKeyManager() {
          public String chooseClientAlias(String[] types, Principal[] p, Socket s) {
            if (types == null || types.length == 0) return "app";
            for (String t : types) if (t != null && t.startsWith("EC")) return "app";
            return null;
          }

          public String chooseEngineClientAlias(String[] t, Principal[] p, SSLEngine e) {
            return chooseClientAlias(t, p, null);
          }

          public String[] getClientAliases(String t, Principal[] p) {
            return t.startsWith("EC") ? new String[] {"app"} : null;
          }

          public String chooseServerAlias(String t, Principal[] p, Socket s) {
            return null;
          }

          public String[] getServerAliases(String t, Principal[] p) {
            return null;
          }

          public X509Certificate[] getCertificateChain(String a) {
            return "app".equals(a) ? new X509Certificate[] {leaf} : null;
          }

          public PrivateKey getPrivateKey(String a) {
            return "app".equals(a) ? key : null;
          }
        };
    X509TrustManager tm =
        new X509TrustManager() {
          public X509Certificate[] getAcceptedIssuers() {
            return new X509Certificate[0];
          }

          public void checkClientTrusted(X509Certificate[] c, String a)
              throws CertificateException {
            throw new CertificateException();
          }

          public void checkServerTrusted(X509Certificate[] c, String a)
              throws CertificateException {
            try {
              if (c == null || c.length == 0 || !pin.equals(fingerprint(c[0])))
                throw new CertificateException("电脑密钥不匹配");
              c[0].checkValidity();
              c[0].verify(c[0].getPublicKey());
              for (java.util.List<?> n : c[0].getSubjectAlternativeNames())
                if (Integer.valueOf(7).equals(n.get(0)) && host.equals(n.get(1))) return;
              throw new CertificateException("IP 地址不匹配");
            } catch (Exception e) {
              throw new CertificateException(e);
            }
          }
        };
    SSLContext ctx = SSLContext.getInstance("TLSv1.3");
    ctx.init(new KeyManager[] {km}, new TrustManager[] {tm}, null);
    sockets = ctx.getSocketFactory();
  }

  HttpsURLConnection connect(String path, boolean get) throws Exception {
    return open(path, get, null);
  }

  // A caller may use only the verified Wi-Fi for this one dedicated verb.
  // Keep Android classes out of this transport so the JVM can test it.
  interface Direct {
    URLConnection open(URL url) throws IOException;
  }

  HttpsURLConnection display(Direct route) throws Exception {
    if (route == null) throw new IOException("缺少配对网络");
    return open("power/display", false, route);
  }

  private HttpsURLConnection open(String path, boolean get, Direct route) throws Exception {
    if (route == null && !path.matches(
        "(enroll|state|leave|cmd|power/(prepare|beat|confirm|cancel)|fetch/[a-f0-9]{48}|link/(chunk|offset|list|get|url|send|delete)([?][a-zA-Z0-9=&%_-]*)?)"))
      throw new IOException("无效的请求");
    URL url = new URL("https://" + host + ":39822/" + path);
    HttpsURLConnection c = (HttpsURLConnection)
        (route == null ? url.openConnection(Proxy.NO_PROXY) : route.open(url));
    c.setSSLSocketFactory(sockets);
    c.setInstanceFollowRedirects(false);
    c.setUseCaches(false);
    c.setConnectTimeout(4800);
    c.setReadTimeout(get ? 90000 : 16000);
    c.setRequestProperty("X-Yao", "1");
    c.setRequestProperty("Accept-Encoding", "identity");
    if (!get) {
      c.setRequestMethod("POST");
      c.setDoOutput(true);
    }
    return c;
  }
}

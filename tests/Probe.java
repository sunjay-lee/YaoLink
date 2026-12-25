package cn.yaolink.lan;

import java.io.*;
import java.nio.charset.StandardCharsets;
import java.security.*;
import java.security.cert.X509Certificate;
import javax.net.ssl.*;

public class Probe {
  public static void main(String[] a) throws Exception {
    KeyStore ks = KeyStore.getInstance("PKCS12");
    char[] password = "test-only".toCharArray();
    try (FileInputStream f = new FileInputStream(a[0])) {
      ks.load(f, password);
    }
    X509Certificate cert = (X509Certificate) ks.getCertificate("test");
    PrivateKey key = (PrivateKey) ks.getKey("test", password);
    if (Boolean.getBoolean("useConscrypt")) {
      Provider provider =
          (Provider) Class.forName("org.conscrypt.Conscrypt").getMethod("newProvider").invoke(null);
      Security.insertProviderAt(provider, 1);
      Security.addProvider(new SigningProvider());
      key = new SigningProvider.Opaque(key);
    }
    SecureLink target = new SecureLink(a[1], a[2], key, cert);
    HttpsURLConnection c = target.connect(a[3], false);
    byte[] b = a[4].getBytes(StandardCharsets.UTF_8);
    c.setFixedLengthStreamingMode(b.length);
    try (OutputStream o = c.getOutputStream()) {
      o.write(b);
    }
    int code = c.getResponseCode();
    System.out.println(code + " " + SecureLink.fingerprint(cert));
    if (code == 200)
      System.out.println(new String(c.getInputStream().readAllBytes(), StandardCharsets.UTF_8));
    c.disconnect();
  }
}

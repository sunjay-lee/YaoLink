package cn.yaolink.lan;

import android.app.*;
import android.content.*;
import android.graphics.Color;
import android.net.Uri;
import android.os.*;
import android.provider.MediaStore;
import android.security.keystore.*;
import android.util.Base64;
import android.view.*;
import android.webkit.*;
import android.widget.*;
import java.io.*;
import java.security.*;
import java.security.cert.X509Certificate;
import java.security.spec.ECGenParameterSpec;
import java.util.*;
import java.util.concurrent.*;
import javax.net.ssl.*;
import org.json.*;

public class Main extends Activity {
  static final String ROOT = "https://appassets.androidplatform.net/";
  // Keep previously working enrollments. A new scan must not reuse a 3.0.0 key
  // whose authorized digests are immutable, even after an in-place APK upgrade.
  static final String LEGACY = "YaoLink-v3", TLS_KEY = "YaoLink-v3-tls1";
  WebView web;
  final ComputerControls controls = new ComputerControls(this);
  ValueCallback<Uri[]> files;
  SharedPreferences prefs;
  volatile SecureLink link;
  volatile String identity = "";
  ExecutorService pool = Executors.newFixedThreadPool(5);
  volatile boolean gone;
  volatile boolean foreground;
  final ConcurrentMap<String, HttpsURLConnection> active = new ConcurrentHashMap<>();

  SecureLink savedLink(String host, String pin) throws Exception {
    String alias = prefs.getString("keyAlias", LEGACY);
    if (!TLS_KEY.equals(alias) && !LEGACY.equals(alias))
      throw new KeyStoreException("Missing identity");
    return createLink(host, pin, alias);
  }

  synchronized SecureLink createLink(String host, String pin, String alias) throws Exception {
    KeyStore ks = KeyStore.getInstance("AndroidKeyStore");
    ks.load(null);
    if (!ks.containsAlias(alias)) {
      if (!TLS_KEY.equals(alias)) throw new KeyStoreException("Missing legacy identity");
      KeyPairGenerator kp = KeyPairGenerator.getInstance("EC", "AndroidKeyStore");
      kp.initialize(
          new KeyGenParameterSpec.Builder(
                  alias, KeyProperties.PURPOSE_SIGN | KeyProperties.PURPOSE_VERIFY)
              .setAlgorithmParameterSpec(new ECGenParameterSpec("secp256r1"))
              // Conscrypt hashes the TLS transcript before asking Keystore to sign.
              .setDigests(KeyProperties.DIGEST_SHA256, KeyProperties.DIGEST_NONE)
              .build());
      kp.generateKeyPair();
    }
    X509Certificate cert = (X509Certificate) ks.getCertificate(alias);
    identity = SecureLink.fingerprint(cert).substring(0, 8).toUpperCase(Locale.ROOT);
    return new SecureLink(host, pin, (PrivateKey) ks.getKey(alias, null), cert);
  }

  void script(String js) {
    runOnUiThread(
        () -> {
          if (!gone) web.evaluateJavascript(js, null);
        });
  }

  void notification(String s) {
    runOnUiThread(() -> Toast.makeText(this, s, Toast.LENGTH_LONG).show());
  }

  void boot() {
    pool.execute(
        () -> {
          try {
            if (prefs.contains("ip"))
              link = savedLink(prefs.getString("ip", ""), prefs.getString("pin", ""));
            script("startApp()");
          } catch (Exception e) {
            script("scanError('设备凭据不可用，请重新配对。')");
          }
        });
  }

  protected void onCreate(Bundle b) {
    super.onCreate(b);
    prefs = getSharedPreferences("YaoLink", MODE_PRIVATE);
    web = new WebView(this);
    web.setBackgroundColor(Color.rgb(17, 22, 19));
    web.setFilterTouchesWhenObscured(true);
    web.setOnTouchListener((v, event) -> {
      int flags = MotionEvent.FLAG_WINDOW_IS_OBSCURED | MotionEvent.FLAG_WINDOW_IS_PARTIALLY_OBSCURED;
      if (event.getActionMasked() == MotionEvent.ACTION_UP && (event.getFlags() & flags) == 0)
        controls.gesture();
      return false;
    });
    web.setOnKeyListener((v, code, event) -> {
      if (event.getAction() == KeyEvent.ACTION_UP && (code == KeyEvent.KEYCODE_ENTER
          || code == KeyEvent.KEYCODE_DPAD_CENTER || code == KeyEvent.KEYCODE_SPACE)) controls.gesture();
      return false;
    });
    FrameLayout root = new FrameLayout(this);
    root.setBackgroundColor(Color.rgb(17, 22, 19));
    root.addView(web);
    root.setOnApplyWindowInsetsListener(
        (v, i) -> {
          v.setPadding(
              i.getSystemWindowInsetLeft(),
              i.getSystemWindowInsetTop(),
              i.getSystemWindowInsetRight(),
              i.getSystemWindowInsetBottom());
          return i.consumeSystemWindowInsets();
        });
    setContentView(root);
    WebSettings s = web.getSettings();
    s.setJavaScriptEnabled(true);
    s.setDomStorageEnabled(true);
    s.setAllowFileAccess(false);
    s.setAllowContentAccess(false);
    s.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
    web.addJavascriptInterface(new Bridge(), "YaoNative");
    web.setWebViewClient(
        new WebViewClient() {
          public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
            return true;
          }

          public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest r) {
            Uri u = r.getUrl();
            String p = u.getPath();
            if (r.getUrl().toString().startsWith(ROOT)
                && p.matches("/(phone.html|logo.svg|ui.css|controls.css|icons.js|native.js|link.js|phone.js)")) {
              String mime =
                  p.endsWith("js")
                      ? "application/javascript"
                      : p.endsWith("css")
                          ? "text/css"
                          : p.endsWith("svg") ? "image/svg+xml" : "text/html";
              try {
                Map<String, String> h = new HashMap<>();
                h.put(
                    "Content-Security-Policy",
                    "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline';"
                        + " img-src 'self' blob: data: https://*.hdslb.com https://*.biliimg.com;"
                        + " base-uri 'none'; form-action 'none'; frame-src 'none'");
                h.put("Cache-Control", "no-store");
                h.put("Referrer-Policy", "no-referrer");
                return new WebResourceResponse(
                    mime, "UTF-8", 200, "OK", h, getAssets().open(p.substring(1)));
              } catch (Exception ignored) {
              }
            }
            if (!r.isForMainFrame()
                && "https".equals(u.getScheme())
                && u.getHost() != null
                && u.getHost().matches("([a-zA-Z0-9-]+\\.)+(hdslb\\.com|biliimg\\.com)")
                && p != null
                && p.startsWith("/bfs/")) return null;
            return new WebResourceResponse(
                "text/plain", "UTF-8", new ByteArrayInputStream(new byte[0]));
          }

          public void onPageFinished(WebView v, String url) {
            if (url.equals(ROOT + "phone.html")) boot();
          }
        });
    web.setWebChromeClient(
        new WebChromeClient() {
          public boolean onShowFileChooser(
              WebView v, ValueCallback<Uri[]> cb, FileChooserParams params) {
            if (files != null) files.onReceiveValue(null);
            files = cb;
            Intent pick =
                new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE);
            String[] types = params.getAcceptTypes();
            pick.setType(types.length > 0 && types[0].startsWith("image/") ? "image/*" : "*/*");
            pick.putExtra(
                Intent.EXTRA_ALLOW_MULTIPLE,
                params.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE);
            try {
              startActivityForResult(pick, 11);
            } catch (Exception e) {
              files = null;
              cb.onReceiveValue(null);
            }
            return true;
          }
        });
    web.loadUrl(ROOT + "phone.html");
  }

  public void onBackPressed() {
    script("appBack()");
  }

  protected void onResume() {
    super.onResume();
    foreground = true;
    if (web != null) {
      web.onResume();
      script("if(typeof refreshControls==='function')refreshControls();"
          + "if(typeof resumeComputerControls==='function')resumeComputerControls()");
    }
  }

  protected void onPause() {
    foreground = false;
    if (web != null) web.onPause();
    super.onPause();
  }

  protected void onDestroy() {
    gone = true;
    controls.destroy();
    if (search != null) search.stop();
    for (HttpsURLConnection c : active.values()) c.disconnect();
    pool.shutdownNow();
    web.removeJavascriptInterface("YaoNative");
    web.destroy();
    super.onDestroy();
  }

  protected void onActivityResult(int req, int status, Intent data) {
    super.onActivityResult(req, status, data);
    if (req == ComputerControls.QUICK) {
      String outcome = status == RESULT_OK && data != null ? data.getStringExtra("outcome") : null;
      if ("already".equals(outcome)) DisplayWake.request(this, data);
      if (outcome != null && outcome.matches("[a-z]{1,20}"))
        script("if(typeof controlResult==='function')controlResult(" + JSONObject.quote(outcome) + ")");
      return;
    }
    if (req == 11 && files != null) {
      ArrayList<Uri> a = new ArrayList<>();
      if (status == RESULT_OK && data != null) {
        ClipData clip = data.getClipData();
        if (clip != null) {
          for (int i = 0; i < clip.getItemCount(); i++) a.add(clip.getItemAt(i).getUri());
        } else if (data.getData() != null) a.add(data.getData());
      }
      a.removeIf(u -> u == null || !"content".equals(u.getScheme()));
      files.onReceiveValue(a.isEmpty() ? null : a.toArray(new Uri[0]));
      files = null;
    }
    if (req == 12 && status == RESULT_OK && data != null) {
      String qr = data.getStringExtra("qr");
      pool.execute(
          () -> {
            try {
              String[] parts = qr.split("\\|", -1);
              if (parts.length != 4
                  || !parts[0].equals("yaolink3")
                  || !parts[3].matches("[a-f0-9]{48}")) throw new IOException();
              link = createLink(parts[1], parts[2], TLS_KEY);
              String body =
                  new JSONObject().put("Name", Build.MODEL).put("Code", parts[3]).toString();
              script("enrollApp(" + JSONObject.quote(body) + ")");
            } catch (Exception e) {
              if (e instanceof IOException) script("scanError('Q01 · 请扫描电脑管理页内的 App 专用二维码')");
              else script("scanError('K01 · 手机无法创建配对密钥，请解锁手机并重新扫码')");
            }
          });
    }
  }

  void reply(String id, int status, String result) {
    script(
        "nativeReply("
            + JSONObject.quote(id)
            + ","
            + status
            + ","
            + JSONObject.quote(result)
            + ")");
  }

  void call(
      String id, SecureLink server, String path, String headers, byte[] bytes, String download) {
    HttpsURLConnection c = null;
    try {
      if (server == null) throw new IOException();
      boolean get = path.startsWith("fetch/");
      c = server.connect(path, get);
      active.put(id, c);
      if (!get) {
        JSONObject hs = new JSONObject(headers);
        for (Iterator<String> it = hs.keys(); it.hasNext(); ) {
          String k = it.next();
          if (k.matches("X-(Resume|Size|Name|Offset|Stamp|Relative|Count|Group)"))
            c.setRequestProperty(k, hs.getString(k));
        }
        c.setFixedLengthStreamingMode(bytes.length);
        try (OutputStream o = c.getOutputStream()) {
          o.write(bytes);
        }
      }
      int code = c.getResponseCode();
      if (code == 200 && download != null) {
        save(c, download);
        reply(id, 200, "true");
        return;
      }
      InputStream source = code >= 400 ? c.getErrorStream() : c.getInputStream();
      ByteArrayOutputStream buf = new ByteArrayOutputStream();
      if (source != null)
        try (InputStream in = source) {
          byte[] b = new byte[16384];
          int n;
          while ((n = in.read(b)) != -1) {
            if (buf.size() + n > 12 * 1024 * 1024) throw new IOException();
            buf.write(b, 0, n);
          }
        }
      if (path.equals("enroll")
          && code == 200
          && !prefs
              .edit()
              .putString("ip", server.host)
              .putString("pin", server.pin)
              .putString("keyAlias", TLS_KEY)
              .commit()) throw new IOException();
      reply(id, code, buf.toString("UTF-8"));
    } catch (Exception e) {
      String tls = SecureLink.tlsIssue(e);
      if (tls != null) reply(id, 495, tls);
      else if (e instanceof java.net.SocketTimeoutException)
        reply(id, 503, "N02 · 连接超时，请检查手机网络、电脑防火墙和端口 39822");
      else
        reply(
            id, 503, download != null ? "下载中断，请检查连接和可用空间" : "N01 · 未连上电脑，请确认同一网络、电脑 IP 和端口 39822");
    } finally {
      active.remove(id);
      if (c != null) c.disconnect();
    }
  }

  void save(HttpsURLConnection c, String name) throws Exception {
    ContentResolver r = getContentResolver();
    ContentValues v = new ContentValues();
    v.put(MediaStore.MediaColumns.DISPLAY_NAME, name.replace('/', '_').replace('\\', '_'));
    v.put(MediaStore.MediaColumns.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS + "/YaoLink");
    v.put(MediaStore.MediaColumns.IS_PENDING, 1);
    String type = c.getContentType();
    v.put(
        MediaStore.MediaColumns.MIME_TYPE,
        type != null && type.startsWith("image/") ? type : "application/octet-stream");
    Uri u = r.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, v);
    if (u == null) throw new IOException();
    try {
      try (OutputStream out = r.openOutputStream(u);
          InputStream in = c.getInputStream()) {
        byte[] b = new byte[131072];
        long total = 0;
        int n;
        while ((n = in.read(b)) != -1) {
          out.write(b, 0, n);
          total += n;
        }
        if (c.getContentLengthLong() >= 0 && total != c.getContentLengthLong())
          throw new EOFException();
      }
      v.clear();
      v.put(MediaStore.MediaColumns.IS_PENDING, 0);
      if (r.update(u, v, null, null) < 1) throw new IOException();
    } catch (Exception e) {
      r.delete(u, null, null);
      throw e;
    }
  }

  Discovery search;
  long lastLookup;

  void migrate(String ip, boolean manual) {
    SecureLink original = link;
    if (original == null) return;
    pool.execute(
        () -> {
          HttpsURLConnection c = null;
          try {
            SecureLink candidate = savedLink(ip, original.pin);
            c = candidate.connect("state", false);
            c.setFixedLengthStreamingMode(2);
            try (OutputStream o = c.getOutputStream()) {
              o.write(new byte[] {123, 125});
            }
            if (c.getResponseCode() != 200) throw new IOException();
            if (link == original && !gone) {
              link = candidate;
              prefs.edit().putString("ip", ip).putString("pin", candidate.pin).commit();
              script("foundHost()");
              if (manual) notification("电脑身份已核对，连接地址已更新");
            }
          } catch (Exception e) {
            if (manual) {
              String reason = SecureLink.tlsIssue(e);
              notification(reason != null ? reason : "无法核对已配对的电脑，未更改地址");
            }
          } finally {
            if (c != null) c.disconnect();
          }
        });
  }

  public final class Bridge {
    @JavascriptInterface
    public int unlockState() {
      if (Build.VERSION.SDK_INT < 30) return 0;
      if (cn.yaolink.unlock.Main.isReady(Main.this)) return 2;
      return cn.yaolink.unlock.Main.pairedTarget(Main.this).isEmpty() ? 1 : 3;
    }

    @JavascriptInterface
    public String unlockTarget() {
      return cn.yaolink.unlock.Main.pairedTarget(Main.this);
    }

    @JavascriptInterface
    public void unlockSetup() {
      runOnUiThread(() -> controls.launch(false));
    }

    @JavascriptInterface
    public void unlockScreen() {
      runOnUiThread(() -> controls.launch(true));
    }

    @JavascriptInterface
    public void requestLock(String id, String ip) {
      runOnUiThread(() -> controls.request(id, ip, PowerRequest.LOCK, 0));
    }

    @JavascriptInterface
    public void requestSleep(String id, String ip) {
      runOnUiThread(() -> controls.request(id, ip, PowerRequest.SLEEP, 0));
    }

    @JavascriptInterface
    public void stopSessionRequest(String id) {
      runOnUiThread(() -> controls.stop(id));
    }

    @JavascriptInterface
    public void requestShutdown(String id, String ip, int delay) {
      runOnUiThread(() -> controls.request(id, ip, PowerRequest.SHUTDOWN, delay));
    }

    @JavascriptInterface
    public void copyText(String value) {
      if (value.length() <= 16384)
        runOnUiThread(
            () -> {
              ((ClipboardManager) getSystemService(CLIPBOARD_SERVICE))
                  .setPrimaryClip(ClipData.newPlainText("YaoLink", value));
            });
    }

    @JavascriptInterface
    public void pasteText() {
      runOnUiThread(
          () -> {
            ClipData data =
                ((ClipboardManager) getSystemService(CLIPBOARD_SERVICE)).getPrimaryClip();
            if (data == null || data.getItemCount() < 1 || data.getItemAt(0).getText() == null) {
              notification("请先复制文字，图片请使用选图片");
              return;
            }
            String value = data.getItemAt(0).getText().toString();
            if (value.length() > 16384) {
              notification("文字过长");
              return;
            }
            script("document.getElementById('draft').value=" + JSONObject.quote(value));
          });
    }

    @JavascriptInterface
    public void address(String ip) {
      migrate(ip.trim(), true);
    }

    @JavascriptInterface
    public void discover() {
      runOnUiThread(
          () -> {
            if (gone || link == null || SystemClock.elapsedRealtime() - lastLookup < 12000) return;
            lastLookup = SystemClock.elapsedRealtime();
            search =
                new Discovery(
                    Main.this,
                    link.pin,
                    ip -> {
                      if (!gone && link != null && !ip.equals(link.host)) migrate(ip, false);
                    });
            search.start();
          });
    }

    byte[] pending;
    int used;

    @JavascriptInterface
    public String host() {
      return link == null ? "" : link.host;
    }

    @JavascriptInterface
    public String identity() {
      return identity;
    }

    @JavascriptInterface
    public void scan() {
      runOnUiThread(() -> startActivityForResult(new Intent(Main.this, Scan.class), 12));
    }

    @JavascriptInterface
    public void forget() {
      prefs.edit().clear().commit();
      link = null;
    }

    @JavascriptInterface
    public void home() {
      runOnUiThread(() -> moveTaskToBack(true));
    }

    @JavascriptInterface
    public void cancel(String id) {
      HttpsURLConnection c = active.get(id);
      if (c != null) pool.execute(c::disconnect);
    }

    @JavascriptInterface
    public boolean begin(int size) {
      if (size < 0 || size > 12582912) return false;
      pending = new byte[size];
      used = 0;
      return true;
    }

    @JavascriptInterface
    public boolean push(String data) {
      if (data.length() > 300000 || pending == null) return false;
      byte[] b = Base64.decode(data, Base64.NO_WRAP);
      if (used + b.length > pending.length) return false;
      System.arraycopy(b, 0, pending, used, b.length);
      used += b.length;
      return true;
    }

    @JavascriptInterface
    public void send(
        String id, String path, String headers, String text, boolean binary, String dest) {
      if (path.startsWith("power/")) {
        if (!path.equals("power/cancel")) {
          reply(id, 403, "必须先验证本人");
          return;
        }
        if (!foreground || binary || !dest.isEmpty() || text == null || text.length() > 160) {
          reply(id, 409, "请返回 App 查看关机状态");
          return;
        }
        try {
          JSONObject input = new JSONObject(text);
          String job = input.getString("ID");
          if (!PowerRequest.SHUTDOWN.equals(input.opt("Action")) || !job.matches("[0-9a-f]{48}"))
            throw new IllegalArgumentException();
          byte[] body = new JSONObject().put("Action", PowerRequest.SHUTDOWN)
              .put("ID", job).toString().getBytes(java.nio.charset.StandardCharsets.UTF_8);
          SecureLink target = link;
          pool.execute(() -> call(id, target, path, "{}", body, null));
        } catch (Exception invalid) {
          reply(id, 400, "无效的关机请求");
        }
        return;
      }
      byte[] body = binary ? pending : text.getBytes(java.nio.charset.StandardCharsets.UTF_8);
      if (binary) {
        pending = null;
        if (body == null || body.length != used) {
          reply(id, 400, "分块不完整");
          return;
        }
      }
      SecureLink s = link;
      pool.execute(() -> call(id, s, path, headers, body, dest.isEmpty() ? null : dest));
    }
  }
}

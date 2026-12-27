package cn.yaolink.lan;

import android.content.Intent;
import android.net.Network;
import android.os.SystemClock;
import java.io.OutputStream;
import java.net.Proxy;
import java.nio.charset.StandardCharsets;
import javax.net.ssl.HttpsURLConnection;
import org.json.JSONObject;

/** One optional display-idle reset after detecting an already open desktop. */
final class DisplayWake {
  private DisplayWake() {}

  @SuppressWarnings("deprecation")
  static void request(Main app, Intent result) {
    if (result == null || !"already".equals(result.getStringExtra("outcome"))) return;
    SecureLink server = app.link;
    String host = result.getStringExtra("displayHost");
    String ip = result.getStringExtra("displayIP");
    Network net = result.getParcelableExtra("displayNetwork");
    if (net == null || server == null || !server.host.equals(ip) || host == null || host.isEmpty()) return;
    final String target = host + " · " + ip;
    if (!target.equals(cn.yaolink.unlock.Main.pairedTarget(app))) return;
    long deadline = SystemClock.elapsedRealtime() + 3000;
    // Activity results can precede onResume. Never queue a retry for later.
    app.web.post(() -> {
      if (!live(app, server, deadline)) return;
      app.pool.execute(() -> {
        HttpsURLConnection c = null;
        try {
          if (!live(app, server, deadline)) return;
          byte[] body = new JSONObject().put("Host", host).put("IP", ip)
              .toString().getBytes(StandardCharsets.UTF_8);
          c = server.display(url -> net.openConnection(url, Proxy.NO_PROXY));
          c.setConnectTimeout(1800);
          c.setReadTimeout(1800);
          c.setRequestProperty("Content-Type", "application/json");
          c.setFixedLengthStreamingMode(body.length);
          try (OutputStream out = c.getOutputStream()) {
            if (!live(app, server, deadline)
                || !target.equals(cn.yaolink.unlock.Main.pairedTarget(app))) return;
            out.write(body);
          }
          c.getResponseCode();
        } catch (Exception ignored) {
          // A missing session grant, old desktop or network interruption
          // does not change the verified login result. No fallback or replay.
        } finally {
          if (c != null) c.disconnect();
        }
      });
    });
  }

  private static boolean live(Main app, SecureLink server, long deadline) {
    return !app.gone && app.foreground && app.link == server
        && SystemClock.elapsedRealtime() < deadline;
  }
}

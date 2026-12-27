package cn.yaolink.lan;

import java.io.*;
import java.nio.charset.StandardCharsets;
import javax.net.ssl.HttpsURLConnection;
import org.json.JSONObject;

// Immutable ticket obtained from the paired computer, never constructed from
// a JS-supplied ID, computer name or action. A ticket is for one connection.
final class PowerRequest {
  static final String LOCK = "lock", SLEEP = "sleep", SHUTDOWN = "shutdown";
  final SecureLink server;
  final String action, host, id;
  final int delay;
  final long expires;

  static final class Refused extends IOException {
    private static final long serialVersionUID = 1L;
    Refused(String message) { super(message); }
  }

  static boolean legacy(JSONObject state) {
    return !state.has("canSession") && !state.has("canShutdown") && !state.has("action")
        && !state.has("canSchedule") && !state.has("scheduled");
  }

  static boolean allows(JSONObject state, String action) {
    if (state == null) return false;
    if (SHUTDOWN.equals(action))
      return legacy(state) || Boolean.TRUE.equals(state.opt("canShutdown"));
    return (SLEEP.equals(action) || LOCK.equals(action))
        && Boolean.TRUE.equals(state.opt("canSession"));
  }

  static String computer(JSONObject state) throws Refused {
    Object name = state.opt("host");
    if (!(name instanceof String) || ((String) name).trim().isEmpty()
        || ((String) name).length() > 255 || ((String) name).matches("(?s).*[\\p{Cc}\\p{Cf}\\p{Zl}\\p{Zp}].*"))
      throw new Refused("无法核对电脑名称，请检查电脑端。");
    return (String) name;
  }

  private PowerRequest(SecureLink server, String action, int delay, String expectedHost,
                       JSONObject result, long expires) throws Exception {
    this.server = server;
    this.action = action;
    this.delay = delay;
    this.expires = expires;
    this.host = computer(result);
    this.id = result.opt("id") instanceof String ? (String) result.opt("id") : "";
    if (!host.equals(expectedHost) || !id.matches("[0-9a-f]{48}")
        || !"prepared".equals(result.opt("phase")) || !matches(result))
      throw new Refused("未能核对电脑、操作或时间，请重新发起。");
  }

  // A 30 second ticket must explicitly acknowledge a computer-owned timer
  // in BOTH responses. Never downgrade it to the old foreground heartbeat.
  private boolean matches(JSONObject result) {
    if (!allows(result, action) || !host.equals(result.opt("host"))
        || !id.equals(result.opt("id")) || !Integer.valueOf(delay).equals(result.opt("delay"))
        || !(action.equals(result.opt("action")) || (SHUTDOWN.equals(action) && legacy(result))))
      return false;
    if (delay == 30)
      return Boolean.TRUE.equals(result.opt("canSchedule")) && Boolean.TRUE.equals(result.opt("scheduled"));
    return !result.has("scheduled") || Boolean.FALSE.equals(result.opt("scheduled"));
  }

  static PowerRequest prepare(SecureLink server, String action, int delay, JSONObject state)
      throws Exception {
    boolean shutdown = SHUTDOWN.equals(action);
    if (server == null || (delay != 0 && !(shutdown && delay == 30))
        || !allows(state, action)) throw new Refused("此操作未获电脑授权。");
    if (delay == 30 && !Boolean.TRUE.equals(state.opt("canSchedule")))
      throw new Refused("请先更新电脑端，再使用定时关机。");
    String name = computer(state);
    long expires = android.os.SystemClock.elapsedRealtime() + 55000;
    JSONObject body = new JSONObject().put("Action", action).put("Delay", delay);
    if (delay == 30) body.put("Schedule", true);
    JSONObject response = post(server, "power/prepare", body);
    return new PowerRequest(server, action, delay, name, response, expires);
  }

  boolean valid(SecureLink current) {
    return server == current && android.os.SystemClock.elapsedRealtime() < expires;
  }

  JSONObject submit(boolean confirm) throws Exception {
    JSONObject body = new JSONObject().put("Action", action).put("Delay", delay).put("ID", id);
    if (confirm && delay == 30) body.put("Schedule", true);
    JSONObject result = post(server, confirm ? "power/confirm" : "power/cancel", body);
    if (confirm && (!matches(result) || (delay == 30 && !"waiting".equals(result.opt("phase")))))
      throw new IOException("Unexpected confirmation");
    return result;
  }

  static JSONObject state(SecureLink server) throws Exception {
    return post(server, "state", new JSONObject()).optJSONObject("shutdown");
  }

  private static JSONObject post(SecureLink server, String path, JSONObject body) throws Exception {
    HttpsURLConnection c = server.connect(path, false);
    try {
      byte[] bytes = body.toString().getBytes(StandardCharsets.UTF_8);
      c.setRequestProperty("Content-Type", "application/json; charset=UTF-8");
      c.setFixedLengthStreamingMode(bytes.length);
      try (OutputStream out = c.getOutputStream()) { out.write(bytes); }
      int status = c.getResponseCode();
      int limit = status == 200 && "state".equals(path) ? 12 * 1024 * 1024 : 16384;
      InputStream source = status >= 400 ? c.getErrorStream() : c.getInputStream();
      ByteArrayOutputStream buf = new ByteArrayOutputStream();
      if (source != null) {
        try (InputStream in = source) {
          byte[] block = new byte[8192];
          int n;
          while ((n = in.read(block)) != -1) {
            if (buf.size() + n > limit) throw new IOException("Response too large");
            buf.write(block, 0, n);
          }
        }
      }
      String payload = buf.toString("UTF-8").trim();
      if (status == 400 || status == 401 || status == 403 || status == 409 || status == 425)
        throw new Refused(!payload.isEmpty() && payload.length() < 200 ? payload : "电脑未允许本次操作。");
      if (status != 200) throw new IOException("Power request failed");
      return new JSONObject(payload);
    } finally {
      c.disconnect();
    }
  }
}

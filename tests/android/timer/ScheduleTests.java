package cn.yaolink.lan;

import java.io.IOException;
import org.json.JSONObject;

final class ScheduleTests {
  private static final String ID = "a".repeat(48);
  private static final SecureLink server = new SecureLink();
  private static int checks;

  private static void check(boolean ok) {
    if (!ok) throw new AssertionError("Failed check " + (checks + 1));
    checks++;
  }

  interface Attempt { void run() throws Exception; }
  private static void denied(Attempt op) throws Exception {
    try { op.run(); } catch (IOException expected) { checks++; return; }
    throw new AssertionError("Unexpected approval");
  }

  private static JSONObject state() {
    return new JSONObject().put("host","Home-PC").put("canShutdown",true)
        .put("canSession",true).put("canSchedule",true).put("scheduled",false);
  }

  private static JSONObject reply(String phase) {
    return state().put("action","shutdown").put("id",ID).put("delay",30)
        .put("scheduled",true).put("phase",phase);
  }

  private static void checkSent(String endpoint, boolean schedule) {
    check(("power/" + endpoint).equals(server.path));
    check("shutdown".equals(server.sent.opt("Action")));
    check(Integer.valueOf(30).equals(server.sent.opt("Delay")));
    check(schedule ? Boolean.TRUE.equals(server.sent.opt("Schedule")) : !server.sent.has("Schedule"));
    check(endpoint.equals("prepare") ? !server.sent.has("ID") : ID.equals(server.sent.opt("ID")));
  }

  public static void main(String[] args) throws Exception {
    for (Object value : new Object[]{null, false, "true", 1})
      denied(() -> PowerRequest.prepare(server, "shutdown", 30, state().put("canSchedule",value)));
    denied(() -> PowerRequest.prepare(server, "shutdown", 30, state().put("canShutdown",false)));
    denied(() -> PowerRequest.prepare(server, "shutdown", 30, new JSONObject().put("host","Old")));
    denied(() -> PowerRequest.prepare(server, "shutdown", 10, state()));
    denied(() -> PowerRequest.prepare(server, "lock", 30, state()));
    check(server.calls == 0);

    server.response = reply("prepared");
    PowerRequest timer = PowerRequest.prepare(server,"shutdown",30,state());
    checkSent("prepare",true);
    server.response = reply("waiting");
    timer.submit(true);
    checkSent("confirm",true);
    check(server.calls == 2);

    server.response = reply("prepared");
    PowerRequest abandoned = PowerRequest.prepare(server,"shutdown",30,state());
    server.response = reply("cancelled");
    abandoned.submit(false);
    checkSent("cancel",false);

    for (Object[] bad : new Object[][]{
        {"host","Elsewhere"}, {"action","sleep"}, {"id","bad"}, {"phase","sending"},
        {"delay",0}, {"delay","30"}, {"scheduled",null}, {"scheduled",false},
        {"scheduled","true"}, {"canSchedule",false}, {"canSchedule",null}, {"canShutdown",false}}) {
      String field = (String) bad[0];
      server.response = reply("prepared").put(field,bad[1]);
      denied(() -> PowerRequest.prepare(server,"shutdown",30,state()));
      server.response = reply("prepared");
      PowerRequest good = PowerRequest.prepare(server,"shutdown",30,state());
      server.response = reply("waiting").put(field,bad[1]);
      denied(() -> good.submit(true));
    }
    // Legacy immediate shutdown must still work without new fields.
    JSONObject old = new JSONObject().put("host","Old");
    server.response = new JSONObject().put("host","Old").put("id",ID).put("phase","prepared").put("delay",0);
    PowerRequest immediate = PowerRequest.prepare(server,"shutdown",0,old);
    check(!server.sent.has("Schedule"));
    server.response.put("phase","sending");
    immediate.submit(true);
    check(!server.sent.has("Schedule"));
    for (String action : new String[]{"lock","sleep","shutdown"}) {
      server.response = reply("prepared").put("action",action).put("delay",0);
      denied(() -> PowerRequest.prepare(server,action,0,state()));
      server.response.put("scheduled",false);
      PowerRequest zero = PowerRequest.prepare(server,action,0,state());
      check(!server.sent.has("Schedule"));
      server.response.put("phase","sending");
      zero.submit(true);
      check(!server.sent.has("Schedule"));
    }
    System.out.println("PASS  " + checks + " native power checks, no network or OS actions.");
  }
}

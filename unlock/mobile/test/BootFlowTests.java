package cn.yaolink.unlock;

import java.io.IOException;

// Virtual clock and scripted replies only. No sockets, broadcasts or credentials.
public final class BootFlowTests {
  private static int checks;

  private static void check(boolean ok, String message) {
    if (!ok) throw new AssertionError(message);
    checks++;
  }

  private static class Fake implements BootFlow.IO {
    final int[] replies;
    final StringBuilder progress = new StringBuilder();
    long now = 5000, probeMs;
    boolean stop;
    int calls, wakes, sleeps, starts;
    int[] challenges = {1};

    Fake(int... replies) { this.replies = replies; }
    public long now() { return now; }
    public boolean cancelled() { return stop; }
    public int status() throws IOException {
      check(calls < replies.length, "unexpected poll");
      now += probeMs;
      return replies[calls++];
    }
    public void wake() throws IOException {
      check(++wakes == 1 && calls == 1 && replies[0] == -1, "unexpected WOL");
    }
    public int begin() throws IOException {
      check(starts < challenges.length, "unexpected login attempt");
      check(calls >= 2 && replies[calls - 1] == 1 && replies[calls - 2] == 1, "unstable readiness");
      return challenges[starts++];
    }
    public void progress(int status, int secondsLeft) {
      check(secondsLeft > 0, "expired progress");
      progress.append(status).append('/').append(secondsLeft).append(' ');
    }
    public void sleep(long ms) throws IOException {
      check(ms > 0 && ms <= 2000, "invalid polling interval");
      now += ms;
      sleeps++;
    }
    void expect(long duration, int result, int polls, int packets, int begins) throws Exception {
      int actual = BootFlow.run(this, now + duration);
      check(actual == result, "expected " + result + ", got " + actual);
      check(calls == polls && wakes == packets && starts == begins, "poll, WOL or challenge count");
    }
    void confirm(long duration, int result, int polls) throws Exception {
      int actual = BootFlow.confirm(this, now + duration);
      check(actual == result, "desktop confirmation expected " + result + ", got " + actual);
      check(calls == polls && wakes == 0 && starts == 0, "desktop confirmation repeated login or WOL");
    }
  }

  private static void expectException(Fake io, int polls, int packets) throws Exception {
    try {
      BootFlow.run(io, io.now + 15000);
      throw new AssertionError("I/O error ignored");
    } catch (IOException expected) {
      check(io.calls == polls && io.wakes == packets, "retried after failure");
    }
  }

  public static void main(String[] args) throws Exception {
    for (int status : new int[]{2, 3, 6, 99}) {
      new Fake(status).expect(10000, status, 1, 0, 0);
      new Fake(-1, -1, 0, status).expect(10000, status, 4, 1, 0);
      new Fake(0, -1, 0, status).expect(10000, status, 4, 0, 0);
      new Fake(5, status).confirm(10000, status, 2);
    }
    new Fake(-4, -4, -1, 0, 1, 1).expect(10000, 1, 6, 0, 1);
    new Fake(-1, -4, 0, 1, 1).expect(10000, 1, 5, 1, 1);
    Fake startup = new Fake(-1, -1, 0, 1, 1);
    startup.expect(7001, 1, 5, 1, 1);
    check(startup.progress.toString().equals("-1/8 -1/6 0/5 1/3 "), "progress or rounding");
    check(startup.sleeps == 4 && startup.now == 11000, "unexpected poll cadence");

    // A transient desktop or a single provider heartbeat is not enough.
    new Fake(7, 0, 1, 0, 1, 1).expect(10000, 1, 6, 0, 1);
    new Fake(-1, 1, 1, 1).expect(10000, 1, 4, 1, 1);
    new Fake(-1, 7, 7, 7).expect(10000, 7, 4, 1, 0);
    new Fake(1, 5, 7, 7).expect(10000, 7, 4, 0, 0);
    new Fake(5, 5, 4, 1, 1).expect(10000, 1, 5, 0, 1);
    new Fake(5,5,5,5,5,5,5,5,5,5,5,5,5).expect(120000, 5, 13, 0, 0);
    Fake race = new Fake(1, 1, 0, 1, 1);
    race.challenges = new int[]{4, 1};
    race.expect(10000, 1, 5, 0, 2);
    Fake concurrent = new Fake(1, 1, 7);
    concurrent.challenges = new int[]{7};
    concurrent.expect(10000, 7, 3, 0, 1);
    Fake denied = new Fake(1, 1);
    denied.challenges = new int[]{3};
    denied.expect(10000, 3, 2, 0, 1);

    // After approval we only query status. Busy, ready, offline, a transition
    // and a single "unlocked" must not lead to another grant or false success.
    new Fake(5, 5, 0, 4, 1, 7, 0, 7, 7).confirm(30000, 7, 9);
    new Fake(-1, -4, 5, 7, 7).confirm(30000, 7, 5);
    new Fake(1, 1, 1).confirm(4500, -2, 3);
    new Fake(5, 5, 5, 7).confirm(6000, -2, 4);
    new Fake(0, 0, 0).confirm(4500, -2, 3);
    new Fake().confirm(0, -2, 0);
    Fake missed = new Fake(7, 7);
    missed.probeMs = 1000;
    missed.confirm(3500, -2, 2);
    new Fake(7, 7) {
      public int status() throws IOException { if (calls == 1) stop = true; return super.status(); }
    }.confirm(10000, -3, 2);
    try {
      new Fake(5) {
        public int status() throws IOException { throw new IOException("TLS"); }
      }.confirm(10000, -2, 1);
      throw new AssertionError("confirmation ignored TLS failure");
    } catch (IOException expected) { check(true, "confirmation stops on TLS failure"); }

    new Fake().expect(0, -2, 0, 0, 0);
    new Fake().expect(-1, -2, 0, 0, 0);
    Fake late = new Fake(-1);
    late.probeMs = 2000;
    late.expect(2000, -2, 1, 0, 0);
    Fake stale = new Fake(1);
    stale.probeMs = 2001;
    stale.expect(2000, -2, 1, 0, 0);
    Fake offline = new Fake(-1, -1, -1);
    offline.expect(3001, -2, 3, 1, 0);
    check(offline.now == 8001 && offline.sleeps == 3, "overslept deadline");
    new Fake(0, 0, 0).expect(4500, -2, 3, 0, 0);
    new Fake(1, 1) {
      public int begin() throws IOException { now += 500; return super.begin(); }
    }.expect(2000, -2, 2, 0, 1);

    Fake cancelled = new Fake();
    cancelled.stop = true;
    cancelled.expect(10000, -3, 0, 0, 0);
    for (int status : new int[]{-1, 0, 1}) {
      new Fake(status) {
        public int status() throws IOException { stop = true; return super.status(); }
      }.expect(10000, -3, 1, 0, 0);
    }
    new Fake(-1) {
      public void wake() throws IOException { super.wake(); stop = true; }
    }.expect(10000, -3, 1, 1, 0);
    new Fake(0) {
      public void progress(int state, int left) { stop = true; }
      public void sleep(long ms) { throw new AssertionError("slept after cancellation"); }
    }.expect(10000, -3, 1, 0, 0);
    new Fake(0) {
      public void sleep(long ms) { stop = true; }
    }.expect(10000, -3, 1, 0, 0);

    expectException(new Fake() {
      public int status() throws IOException { calls++; throw new IOException("TLS"); }
    }, 1, 0);
    expectException(new Fake(0) {
      public int status() throws IOException {
        if (calls == 0) return super.status();
        calls++;
        throw new IOException("protocol");
      }
    }, 2, 0);
    expectException(new Fake(-1) {
      public void wake() throws IOException { super.wake(); throw new IOException("WOL"); }
    }, 1, 1);
    expectException(new Fake(0) {
      public void sleep(long ms) throws IOException { throw new IOException("wait"); }
    }, 1, 0);
    System.out.println("PASS  " + checks + " boot checks. Stable replies, one-shot wake, no repeat grants, desktop confirmation, cancellation and deadlines.");
  }
}

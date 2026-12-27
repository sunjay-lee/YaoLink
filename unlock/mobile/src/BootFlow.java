package cn.yaolink.unlock;

/** No credential handling here. Status values are the existing v3 read replies. */
final class BootFlow {
  private BootFlow() {}
  static final int TIMEOUT = -2, CANCELLED = -3, CHALLENGE = 1, DESKTOP = 7;
  static final long READY_MS = 120000, CONFIRM_MS = 30000;
  private static final long POLL_MS = 1500;

  // Deliberately no wake, login challenge or signature on the post-grant path.
  interface Watch {
    long now();
    boolean cancelled();
    int status() throws Exception;
    void progress(int state, int secondsLeft);
    void sleep(long ms) throws Exception;
  }

  interface IO extends Watch {
    void wake() throws Exception;
    // Request a challenge only. A stale readiness reply may be superseded
    // before the server even issues one. Never retry a received challenge.
    int begin() throws Exception;
  }

  private static int stop(Watch io, long deadline) {
    return io.cancelled() ? CANCELLED : io.now() >= deadline ? TIMEOUT : 0;
  }

  private static void waitNext(Watch io, long deadline, int state) throws Exception {
    long left = deadline - io.now();
    if (left <= 0 || io.cancelled()) return;
    io.progress(state, (int) Math.min(Integer.MAX_VALUE, 1 + (left - 1) / 1000));
    left = deadline - io.now();
    if (left > 0 && !io.cancelled()) io.sleep(Math.min(left, POLL_MS));
  }

  private static boolean transientState(int state) {
    // Offline / refused, service up, logon provider ready, console changing,
    // busy (including the normal 15 s grant window), or desktop observed.
    return state == -1 || state == -4 || state == 0 || state == 1 || state == 4
        || state == 5 || state == DESKTOP;
  }

  static int run(IO io, long deadline) throws Exception {
    boolean first = true;
    int previous = -99;
    long settleUntil = 0, busySince = -1;
    while (stop(io, deadline) == 0) {
      int state = io.status();
      int stopped = stop(io, deadline);
      if (stopped != 0) return stopped;
      if (!transientState(state)) return state;
      if (first && state == -1) io.wake();
      first = false;
      // After a transport outage, let a stale 4 s LogonUI heartbeat expire.
      if (state < 0) settleUntil = io.now() + 4000;
      if (state == DESKTOP && previous == DESKTOP && io.now() >= settleUntil) return DESKTOP;
      if (state == 1 && previous == 1 && io.now() >= settleUntil) {
        if (stop(io, deadline) != 0) break;
        state = io.begin();
        stopped = stop(io, deadline);
        if (stopped != 0) return stopped;
        if (state == CHALLENGE) return CHALLENGE;
        // Only an explicit state transition before a challenge can be polled
        // again. TLS failures, bad replies and pairing errors are terminal.
        if (state != 4 && state != 5 && state != DESKTOP)
          return state == 0 ? 6 : state;
      }
      if (state != 5) busySince = -1;
      else if (busySince < 0) busySince = io.now();
      else if (io.now() - busySince >= 18000) return 5;
      previous = state;
      waitNext(io, deadline, state);
    }
    return stop(io, deadline);
  }

  static int confirm(Watch io, long deadline) throws Exception {
    boolean seen = false;
    while (stop(io, deadline) == 0) {
      int state = io.status();
      int stopped = stop(io, deadline);
      if (stopped != 0) return stopped;
      if (!transientState(state)) return state;
      if (state == DESKTOP && seen) return DESKTOP;
      seen = state == DESKTOP;
      waitNext(io, deadline, state);
    }
    return stop(io, deadline);
  }
}

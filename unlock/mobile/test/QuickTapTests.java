package cn.yaolink.unlock;

import cn.yaolink.unlock.QuickTap.Page;

/** Exercise the same lifecycle gate used by the Android Activity without a device. */
public final class QuickTapTests {
  static int checks;
  private static void check(boolean actual) {
    if (!actual) throw new AssertionError("Check " + (checks + 1) + " failed");
    checks++;
  }

  public static void main(String[] args) {
    for (int bits = 0; bits < 32; ++bits) {
      boolean boot = (bits & 1) != 0, wake = (bits & 2) != 0;
      boolean restored = (bits & 4) != 0, wasQuick = (bits & 8) != 0, history = (bits & 16) != 0;
      QuickTap tap = new QuickTap(boot, wake, restored, wasQuick, history);
      boolean allow = !history && !restored && boot && !wake;
      boolean setup = !boot && !wake && !history && !(restored && wasQuick);
      check(tap.page == (setup ? Page.SETTINGS : !allow ? Page.DISCARD : Page.BOOT));
      check(!tap.consume(false, false));
      check(!tap.consume(true, false));
      check(!tap.consume(false, true));
      check(tap.consume(true, true) == allow);
      check(!tap.consume(true, true));
      check(!tap.consume(false, false));
      check(!tap.consume(true, true));
      if (allow) {
        check("cancelled".equals(tap.interrupted(false)));
        check("unconfirmed".equals(tap.interrupted(true)));
      }
    }
    System.out.println("PASS  " + checks + " tap checks. Restore, history, focus, repeated taps and interruption.");
  }
}

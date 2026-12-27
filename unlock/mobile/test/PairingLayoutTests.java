package cn.yaolink.unlock;

/** Host-side geometry checks. Android supplies the measured child widths at runtime. */
public final class PairingLayoutTests {
  private static int checks;

  private static void check(boolean ok) {
    if (!ok) throw new AssertionError("Pairing layout check " + (checks + 1) + " failed");
    checks++;
  }

  private static void layout(int screen, int left, int right, float density, int heading,
      int badge, boolean shouldStack) {
    int safe = screen - left - right;
    int gutter = PairingLayout.gutter(safe, density);
    int width = safe - 2 * gutter;
    int gap = Math.round(10 * density);
    boolean stacked = PairingLayout.stack(width, heading, badge, gap);
    check(stacked == shouldStack);
    check(gutter >= Math.round(16 * density));
    check(width <= Math.round(451 * density) + 1);
    // In a vertical LinearLayout each label has the whole content width.
    int badgeLeft = left + gutter + (stacked ? 0 : heading + gap);
    check(badgeLeft + badge <= screen - right - gutter);
  }

  public static void main(String[] args) {
    check(!PairingLayout.stack(168, 100, 58, 10)); // Exact fit.
    check(PairingLayout.stack(167, 100, 58, 10));
    layout(360, 0, 0, 1f, 100, 58, false);       // Typical portrait.
    layout(320, 0, 0, 1f, 200, 94, true);        // Large text.
    layout(320, 0, 0, 1f, 175, 70, false);       // Confirmation and error label.
    layout(320, 0, 64, 1f, 175, 70, true);       // Right cutout.
    layout(320, 64, 0, 1f, 175, 70, true);       // Rotation.
    layout(1080, 0, 0, 3f, 300, 174, false);
    layout(1080, 0, 120, 3f, 600, 282, true);
    layout(2400, 120, 0, 3f, 600, 282, false);   // Expand after stacking.
    System.out.println("PASS  " + checks + " pairing layout geometry checks.");
  }
}

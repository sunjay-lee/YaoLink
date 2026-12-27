package cn.yaolink.unlock;

// TextureView stretches the incoming buffer to its bounds by default. Correct
// that stretch after camera rotation. Only crop the display, never ZXing input.
final class PreviewGeometry {
  static int angle(int sensor, int screen, boolean front) {
    return front ? (720 - sensor - screen) % 360 : (sensor - screen + 360) % 360;
  }

  static float[] fill(int rawWidth, int rawHeight, int angle, int width, int height) {
    if (width <= 0 || height <= 0 || rawWidth <= 0 || rawHeight <= 0) return new float[] {1, 1};
    boolean swap = angle % 180 != 0;
    double source = swap ? (double) rawHeight / rawWidth : (double) rawWidth / rawHeight;
    double factor = source * height / width;
    return new float[] {(float) Math.max(1.0, factor), (float) Math.max(1.0, 1.0 / factor)};
  }

  static double cost(int w, int h, int angle, int viewportW, int viewportH) {
    float[] crop = fill(w, h, angle, viewportW, viewportH);
    return Math.abs(Math.max(w, h) - 1280) + 950 * Math.log(crop[0] * crop[1]);
  }
}

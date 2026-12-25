package cn.yaolink.lan;

import android.Manifest;
import android.app.*;
import android.content.*;
import android.content.pm.PackageManager;
import android.graphics.*;
import android.hardware.Camera;
import android.os.*;
import android.view.*;
import android.widget.*;
import com.google.zxing.*;
import java.util.concurrent.*;

@SuppressWarnings("deprecation")
public class Scan extends Activity implements TextureView.SurfaceTextureListener {
  TextureView screen;
  TextView hint;
  Camera camera;
  boolean resumed;
  int rawWidth, rawHeight, angle;
  long lastRead;

  int dp(int n) {
    return Math.round(getResources().getDisplayMetrics().density * n);
  }

  Button action(String title, boolean primary) {
    Button b = new Button(this);
    b.setText(title);
    b.setTextColor(primary ? 0xff142213 : 0xffcfdbd2);
    b.setTextSize(16);
    b.setAllCaps(false);
    android.graphics.drawable.GradientDrawable bg =
        new android.graphics.drawable.GradientDrawable();
    bg.setColor(primary ? 0xffc5fa80 : 0xff223028);
    bg.setCornerRadius(dp(16));
    b.setBackground(bg);
    LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, dp(52));
    p.setMargins(dp(18), dp(12), dp(18), 0);
    b.setLayoutParams(p);
    return b;
  }

  void fit() {
    int w = screen.getWidth(), h = screen.getHeight();
    float[] scale = PreviewGeometry.fill(rawWidth, rawHeight, angle, w, h);
    Matrix m = new Matrix();
    m.setScale(scale[0], scale[1], w * .5f, h * .5f);
    screen.setTransform(m);
  }

  volatile boolean reading;
  ExecutorService decode = Executors.newSingleThreadExecutor();

  protected void onCreate(Bundle b) {
    super.onCreate(b);
    LinearLayout view = new LinearLayout(this);
    view.setOrientation(LinearLayout.VERTICAL);
    view.setPadding(0, dp(8), 0, dp(16));
    view.setOnApplyWindowInsetsListener(
        (v, i) -> {
          v.setPadding(
              i.getSystemWindowInsetLeft(),
              i.getSystemWindowInsetTop() + dp(8),
              i.getSystemWindowInsetRight(),
              i.getSystemWindowInsetBottom() + dp(16));
          return i.consumeSystemWindowInsets();
        });
    getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
    view.setBackgroundColor(0xff111613);
    hint = new TextView(this);
    hint.setTextColor(0xffc5fa80);
    hint.setTextSize(18);
    hint.setPadding(dp(12), dp(12), dp(12), dp(20));
    hint.setGravity(Gravity.CENTER);
    hint.setText("扫描电脑上的 App 配对码");
    view.addView(hint);
    screen = new TextureView(this);
    screen.setSurfaceTextureListener(this);
    FrameLayout stage = new FrameLayout(this);
    stage.addView(screen, new FrameLayout.LayoutParams(-1, -1));
    stage.addView(
        new View(this) {
          final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);

          @Override
          protected void onDraw(Canvas c) {
            int w = getWidth(), h = getHeight();
            float r = Math.min(w, h) * .38f;
            float x = w * .5f, y = h * .5f;
            paint.setColor(0x5206100b);
            paint.setStyle(Paint.Style.FILL);
            c.drawRect(0, 0, w, y - r, paint);
            c.drawRect(0, y + r, w, h, paint);
            c.drawRect(0, y - r, x - r, y + r, paint);
            c.drawRect(x + r, y - r, w, y + r, paint);
            paint.setColor(0xffc5fa80);
            paint.setStrokeWidth(dp(3));
            paint.setStrokeCap(Paint.Cap.ROUND);
            for (int i = -1; i <= 1; i += 2)
              for (int j = -1; j <= 1; j += 2) {
                c.drawLine(x + i * r, y + j * r, x + i * r * .83f, y + j * r, paint);
                c.drawLine(x + i * r, y + j * r, x + i * r, y + j * r * .83f, paint);
              }
          }
        },
        new FrameLayout.LayoutParams(-1, -1));
    view.addView(stage, new LinearLayout.LayoutParams(-1, 0, 1));
    Button from = action("从相册选择配对码", true);
    from.setOnClickListener(
        v ->
            startActivityForResult(
                new Intent(Intent.ACTION_OPEN_DOCUMENT)
                    .addCategory(Intent.CATEGORY_OPENABLE)
                    .setType("image/*"),
                33));
    view.addView(from);
    Button back = action("返回", false);
    back.setOnClickListener(v -> finish());
    view.addView(back);
    setContentView(view);
    if (checkSelfPermission(Manifest.permission.CAMERA) != PackageManager.PERMISSION_GRANTED)
      requestPermissions(new String[] {Manifest.permission.CAMERA}, 1);
  }

  public void onRequestPermissionsResult(int r, String[] p, int[] a) {
    super.onRequestPermissionsResult(r, p, a);
    start();
  }

  protected void onResume() {
    super.onResume();
    resumed = true;
    start();
  }

  protected void onPause() {
    resumed = false;
    release();
    super.onPause();
  }

  protected void onDestroy() {
    decode.shutdownNow();
    super.onDestroy();
  }

  void release() {
    if (camera != null) {
      camera.setPreviewCallback(null);
      camera.stopPreview();
      camera.release();
      camera = null;
    }
  }

  void start() {
    if (!resumed
        || camera != null
        || !screen.isAvailable()
        || checkSelfPermission(Manifest.permission.CAMERA) != PackageManager.PERMISSION_GRANTED)
      return;
    try {
      int index = 0;
      Camera.CameraInfo info = new Camera.CameraInfo();
      for (int i = 0; i < Camera.getNumberOfCameras(); i++) {
        Camera.getCameraInfo(i, info);
        if (info.facing == Camera.CameraInfo.CAMERA_FACING_BACK) {
          index = i;
          break;
        }
      }
      Camera.getCameraInfo(index, info);
      camera = Camera.open(index);
      int rotation = getWindowManager().getDefaultDisplay().getRotation() * 90;
      angle =
          PreviewGeometry.angle(
              info.orientation, rotation, info.facing == Camera.CameraInfo.CAMERA_FACING_FRONT);
      Camera.Parameters p = camera.getParameters();
      p.setPreviewFormat(ImageFormat.NV21);
      Camera.Size best = null;
      for (Camera.Size s : p.getSupportedPreviewSizes())
        if (best == null
            || PreviewGeometry.cost(s.width, s.height, angle, screen.getWidth(), screen.getHeight())
                < PreviewGeometry.cost(
                    best.width, best.height, angle, screen.getWidth(), screen.getHeight()))
          best = s;
      if (best != null) p.setPreviewSize(best.width, best.height);
      if (p.getSupportedFocusModes() != null
          && p.getSupportedFocusModes().contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE))
        p.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE);
      camera.setParameters(p);
      Camera.Size size = camera.getParameters().getPreviewSize();
      rawWidth = size.width;
      rawHeight = size.height;
      camera.setDisplayOrientation(angle);
      fit();
      camera.setPreviewTexture(screen.getSurfaceTexture());
      camera.setPreviewCallback(
          (data, c) -> {
            long now = SystemClock.elapsedRealtime();
            if (data == null
                || reading
                || !resumed
                || c != camera
                || now - lastRead < 135
                || decode.isShutdown()) return;
            lastRead = now;
            reading = true;
            // ZXing reads luminance only. Do not copy the unused NV21 chroma planes.
            byte[] raw = java.util.Arrays.copyOf(data, size.width * size.height);
            decode.execute(
                () ->
                    read(
                        new PlanarYUVLuminanceSource(
                            raw, size.width, size.height, 0, 0, size.width, size.height, false),
                        false));
          });
      camera.startPreview();
    } catch (Exception e) {
      release();
      hint.setText("相机不可用，可从相册选择配对码");
    }
  }

  void read(LuminanceSource s, boolean gallery) {
    try {
      String value = PairCode.read(s, gallery);
      if (!value.startsWith("yaolink3|") || value.length() > 180) {
        runOnUiThread(() -> hint.setText("请选择 Android App 专用二维码"));
        return;
      }
      runOnUiThread(
          () -> {
            if (!isFinishing() && !isDestroyed() && (gallery || resumed)) {
              setResult(RESULT_OK, new Intent().putExtra("qr", value));
              finish();
            }
          });
    } catch (Exception e) {
      if (gallery) runOnUiThread(() -> hint.setText("无法识别，请选清晰的二维码图片"));
    } finally {
      reading = false;
    }
  }

  protected void onActivityResult(int r, int s, Intent d) {
    super.onActivityResult(r, s, d);
    if (s != RESULT_OK || d == null || d.getData() == null) return;
    decode.execute(
        () -> {
          try {
            Bitmap im =
                ImageDecoder.decodeBitmap(
                    ImageDecoder.createSource(getContentResolver(), d.getData()),
                    (dec, info, src) -> {
                      dec.setAllocator(ImageDecoder.ALLOCATOR_SOFTWARE);
                      dec.setTargetSampleSize(
                          Math.max(
                              1,
                              Math.max(info.getSize().getWidth(), info.getSize().getHeight())
                                  / 1600));
                    });
            int w = im.getWidth(), h = im.getHeight();
            int[] pixels = new int[w * h];
            im.getPixels(pixels, 0, w, 0, 0, w, h);
            read(new RGBLuminanceSource(w, h, pixels), true);
          } catch (Exception e) {
            runOnUiThread(() -> hint.setText("此图片无法读取"));
          }
        });
  }

  public void onSurfaceTextureAvailable(SurfaceTexture st, int w, int h) {
    start();
  }

  public boolean onSurfaceTextureDestroyed(SurfaceTexture st) {
    release();
    return true;
  }

  public void onSurfaceTextureSizeChanged(SurfaceTexture st, int w, int h) {
    fit();
  }

  public void onSurfaceTextureUpdated(SurfaceTexture st) {}
}

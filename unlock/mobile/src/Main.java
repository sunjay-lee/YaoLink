package cn.yaolink.unlock;

import android.app.*;
import android.content.*;
import android.content.res.ColorStateList;
import android.graphics.*;
import android.graphics.drawable.*;
import android.hardware.biometrics.*;
import android.net.ConnectivityManager;
import android.os.*;
import android.provider.Settings;
import android.view.*;
import android.widget.*;
import java.util.Arrays;
import java.util.concurrent.*;
import javax.crypto.SecretKey;
import java.security.Signature;
import java.security.MessageDigest;
import java.security.GeneralSecurityException;
import javax.net.ssl.SSLException;
import cn.yaolink.unlock.QuickTap.Page;

public final class Main extends Activity {
  static final int INK = 0xff111613, CARD = 0xff1c241f, BUTTON = 0xff26312b;
  static final int LIGHT = 0xfff3f6f4, MUTED = 0xffa1b0a7, LIME = 0xffc5fa80, WARN = 0xffffb798;
  static final int DARK = 0xff152314, EDGE = 0xff324039;
  private QuickTap tap;
  private Page page;
  private final Handler timers = new Handler(Looper.getMainLooper());
  private View waitBar;
  private Button cancelWait;
  private boolean pairedNow;
  static final int STRONG = BiometricManager.Authenticators.BIOMETRIC_STRONG;
  private final ExecutorService worker = Executors.newSingleThreadExecutor();
  private Vault vault;
  private Peer peer;
  private ScrollView scroll;
  private LinearLayout body;
  private String phoneCode = "";
  private byte[] pendingPair;
  private boolean forgetting, foreground, resumed, broken;
  private Operation active;
  private String notice = "";
  private boolean warn;

  public static boolean isReady(Context context) {
    return Build.VERSION.SDK_INT >= 30
        && Vault.isReady(context.getSharedPreferences("YaoLinkUnlock", MODE_PRIVATE));
  }

  public static String pairedTarget(Context context) {
    if (Build.VERSION.SDK_INT < 30) return "";
    return Vault.pairedTarget(context.getSharedPreferences("YaoLinkUnlock", MODE_PRIVATE));
  }

  private static final String PAIR_INTERRUPTED =
      "配对中断。如果电脑已显示配对，请在电脑点击「重新配对」再扫码。";

  private static void wipe(byte[] bytes) {
    if (bytes != null) Arrays.fill(bytes, (byte) 0);
  }

  @Override protected void onCreate(Bundle b) {
    Intent request = getIntent();
    tap = new QuickTap(request.getBooleanExtra("startBoot", false), request.hasExtra("wakeOnly"),
        b != null, b != null && b.getBoolean("quick"),
        (request.getFlags() & Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0);
    page = tap.page;
    if (page == Page.SETTINGS) setTheme(android.R.style.Theme_Material_NoActionBar);
    super.onCreate(b);
    // Consume the tap once. A recreation must not turn into either a second
    // grant or a surprise trip to setup after these extras have been removed.
    request.removeExtra("startBoot");
    request.removeExtra("wakeOnly");
    if (Build.VERSION.SDK_INT < 30 || page == Page.DISCARD) {
      if (b != null && b.getBoolean("submitted")) complete("unconfirmed");
      else finish();
      return;
    }
    getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
    if (Build.VERSION.SDK_INT >= 31) getWindow().setHideOverlayWindows(true);
    vault = new Vault(getSharedPreferences("YaoLinkUnlock", MODE_PRIVATE));
    if (vault.bound()) {
      try {
        peer = vault.peer();
        if (page == Page.SETTINGS) loadPhoneCode();
        if (vault.lastCheck() > 2 || vault.lastCheck() < -1) broken = true;
      } catch (Exception e) { broken = true; }
    }
    if (page != Page.SETTINGS) {
      if (broken || peer == null || !isReady(this)) { complete("unpaired"); return; }
      quickOverlay();
      return;
    }
    pairedNow = b != null && b.getBoolean("pairedNow") && !broken && isReady(this);
    getWindow().setStatusBarColor(INK);
    getWindow().setNavigationBarColor(INK);
    getWindow().setDecorFitsSystemWindows(false);
    LinearLayout frame = new LinearLayout(this);
    frame.setOrientation(LinearLayout.VERTICAL);
    frame.setBackgroundColor(INK);
    frame.addView(header(), new LinearLayout.LayoutParams(-1, -2));
    View divider = new View(this);
    divider.setBackgroundColor(0x149cbd9d);
    frame.addView(divider, new LinearLayout.LayoutParams(-1, dp(1)));
    scroll = new ScrollView(this);
    scroll.setBackground(new GradientDrawable(GradientDrawable.Orientation.TOP_BOTTOM,
        new int[]{0xff1b271e, INK, INK}));
    frame.addView(scroll, new LinearLayout.LayoutParams(-1, 0, 1));
    scroll.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS);
    scroll.setImportantForContentCapture(View.IMPORTANT_FOR_CONTENT_CAPTURE_NO_EXCLUDE_DESCENDANTS);
    frame.setOnApplyWindowInsetsListener((v, insets) -> {
      Insets i = insets.getInsets(WindowInsets.Type.systemBars()
          | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
      v.setPadding(i.left, i.top, i.right, i.bottom);
      return WindowInsets.CONSUMED;
    });
    body = section(false);
    scroll.addView(body, -1, -2);
    setContentView(frame);
    // Only a fresh setup request opens the camera. Returning from the camera
    // or restoring this Activity must never start another scan automatically.
    if (b == null && !vault.bound() && canAuthenticate()) scan();
  }

  @Override protected void onSaveInstanceState(Bundle out) {
    super.onSaveInstanceState(out);
    out.putBoolean("pairedNow", pairedNow);
    out.putBoolean("quick", page != Page.SETTINGS);
    out.putBoolean("submitted", active != null && active.submitting);
  }

  // Leave the original controls visible. A fast result needs no extra UI.
  private void quickOverlay() {
    getWindow().setBackgroundDrawable(new ColorDrawable(Color.TRANSPARENT));
    getWindow().clearFlags(WindowManager.LayoutParams.FLAG_DIM_BEHIND);
    getWindow().setWindowAnimations(0);
    FrameLayout frame = new FrameLayout(this);
    frame.setOnApplyWindowInsetsListener((v, insets) -> {
      Insets i = insets.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout());
      v.setPadding(i.left + dp(16), i.top, i.right + dp(16), i.bottom + dp(28));
      return WindowInsets.CONSUMED;
    });
    LinearLayout bar = new LinearLayout(this);
    bar.setGravity(Gravity.CENTER_VERTICAL);
    bar.setPadding(dp(16), dp(4), dp(6), dp(4));
    bar.setBackground(shape(CARD, 18));
    bar.setElevation(dp(8));
    bar.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
    ProgressBar spinner = new ProgressBar(this);
    spinner.setIndeterminateTintList(ColorStateList.valueOf(LIME));
    bar.addView(spinner, new LinearLayout.LayoutParams(dp(20), dp(20)));
    TextView text = new TextView(this);
    text.setText("正在等待电脑响应…");
    text.setTextSize(15);
    text.setTextColor(LIGHT);
    text.setPadding(dp(12), 0, dp(6), 0);
    bar.addView(text, new LinearLayout.LayoutParams(-2, -2, 1));
    Button cancel = new Button(this);
    cancel.setText("取消");
    cancel.setTextSize(15);
    cancel.setTextColor(LIME);
    cancel.setBackground(new RippleDrawable(ColorStateList.valueOf(0x40719470), null, shape(LIGHT, 14)));
    cancel.setFilterTouchesWhenObscured(true);
    cancel.setOnClickListener(v -> {
      if (active != null && foreground && resumed && v.hasWindowFocus()) stopWaiting();
    });
    bar.addView(cancel, new LinearLayout.LayoutParams(dp(68), dp(48)));
    bar.setVisibility(View.GONE);
    frame.addView(bar, new FrameLayout.LayoutParams(-2, -2, Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL));
    waitBar = bar;
    cancelWait = cancel;
    setContentView(frame);
  }

  private void waitIfSlow(Operation op) {
    getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
    waitBar.setVisibility(View.INVISIBLE);
    timers.postDelayed(() -> {
      if (op.current() && op.waiting && op.signal == null) waitBar.setVisibility(View.VISIBLE);
    }, 1800);
  }

  private void complete(String outcome) {
    if (isFinishing()) return;
    Intent result = new Intent().putExtra("outcome", outcome);
    // The display request can only target the PC and physical network
    // authenticated by this completed operation. Never take either from JS.
    if ("already".equals(outcome) && active != null && active.pc != null && active.lan != null) {
      result.putExtra("displayHost", active.pc.host)
          .putExtra("displayIP", active.pc.ip.getHostAddress())
          .putExtra("displayNetwork", active.lan.displayNetwork());
    }
    if (active != null) active.cancel();
    timers.removeCallbacksAndMessages(null);
    setResult(RESULT_OK, result);
    finish();
  }

  @Override protected void onStart() {
    super.onStart();
    if (isFinishing()) return;
    foreground = true;
    if (page == Page.SETTINGS) draw();
  }

  @Override protected void onResume() {
    super.onResume();
    resumed = true;
    tryQuickStart();
  }

  @Override public void onWindowFocusChanged(boolean hasFocus) {
    super.onWindowFocusChanged(hasFocus);
    if (hasFocus) tryQuickStart();
  }

  private void tryQuickStart() {
    if (isFinishing() || active != null || !tap.consume(foreground && resumed, hasWindowFocus())) return;
    if (broken || peer == null || !isReady(this)) { complete("unpaired"); return; }
    if (getSystemService(KeyguardManager.class).isDeviceLocked()) { complete("cancelled"); return; }
    startBoot();
  }

  @Override protected void onPause() {
    resumed = false;
    // A system biometric sheet may briefly pause the host. It still cannot
    // authorize unless the Activity has resumed, and onStop always cancels.
    if (page != Page.SETTINGS && !isFinishing() && (active == null || active.signal == null)) {
      if (active != null) stopWaiting();
      else complete("cancelled");
    }
    super.onPause();
  }

  @Override protected void onStop() {
    foreground = false;
    if (active != null && page != Page.SETTINGS) stopWaiting();
    if (active != null) {
      boolean duringPair = active.pairing;
      active.cancel();
      notice = duringPair ? PAIR_INTERRUPTED : "请重新验证指纹。";
      warn = duringPair;
    }
    if (vault != null) discardForm();
    super.onStop();
  }

  @Override protected void onDestroy() {
    if (active != null) active.cancel();
    timers.removeCallbacksAndMessages(null);
    worker.shutdown();
    super.onDestroy();
  }

  private void loadPhoneCode() throws Exception {
    phoneCode = Peer.encode(MessageDigest.getInstance("SHA-256").digest(vault.publicKey())).substring(0,12);
  }

  private void discardForm() {
    forgetting = false;
    wipe(pendingPair);
    pendingPair = null;
    if (!vault.bound()) { peer = null; phoneCode = ""; }
  }

  private void stopWaiting() {
    if (page != Page.SETTINGS) {
      Operation op = active;
      // Close the submission gate before deciding whether a request might
      // already have left the phone.
      op.cancel();
      complete(tap.interrupted(op.submitting || op.confirming));
      return;
    }
    show(active.pairing ? PAIR_INTERRUPTED : "验证已取消。", active.pairing);
  }

  @Override public void onBackPressed() {
    if (active != null) stopWaiting();
    else if (pairedNow) complete("paired");
    else if (forgetting) show("", false);
    else finish();
  }

  private int dp(int v) { return Math.round(v * getResources().getDisplayMetrics().density); }

  private GradientDrawable shape(int color, int radius) {
    GradientDrawable g = new GradientDrawable();
    g.setCornerRadius(dp(radius));
    g.setColor(color);
    return g;
  }

  // The frame has already removed system bars and cutouts. Account for the
  // remaining margins before measuring any children, including on resize.
  private LinearLayout section(boolean toolbar) {
    LinearLayout section = new LinearLayout(this) {
      @Override protected void onMeasure(int widthSpec, int heightSpec) {
        int gutter = PairingLayout.gutter(MeasureSpec.getSize(widthSpec),
            getResources().getDisplayMetrics().density);
        if (toolbar) setPadding(gutter - dp(10), dp(8), gutter, dp(8));
        else setPadding(gutter, dp(20), gutter, dp(28));
        super.onMeasure(widthSpec, heightSpec);
      }
    };
    section.setOrientation(toolbar ? LinearLayout.HORIZONTAL : LinearLayout.VERTICAL);
    return section;
  }

  private LinearLayout header() {
    LinearLayout bar = section(true);
    bar.setGravity(Gravity.CENTER_VERTICAL);
    bar.setMinimumHeight(dp(64));
    View back = new View(this) {
      final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
      @Override protected void onDraw(Canvas canvas) {
        paint.setColor(LIGHT);
        paint.setStrokeWidth(dp(2));
        paint.setStrokeCap(Paint.Cap.ROUND);
        canvas.translate(getWidth() / 2f - dp(2), getHeight() / 2f);
        canvas.drawLine(-dp(8), 0, dp(8), 0, paint);
        canvas.drawLine(-dp(8), 0, -dp(1), -dp(7), paint);
        canvas.drawLine(-dp(8), 0, -dp(1), dp(7), paint);
      }
    };
    back.setBackground(new RippleDrawable(ColorStateList.valueOf(0x40719470), null, shape(LIGHT, 24)));
    back.setContentDescription("返回");
    back.setFilterTouchesWhenObscured(true);
    back.setOnClickListener(v -> { if (foreground && resumed) onBackPressed(); });
    bar.addView(back, new LinearLayout.LayoutParams(dp(48), dp(48)));
    ImageView logo = new ImageView(this);
    logo.setImageDrawable(getApplicationInfo().loadIcon(getPackageManager()));
    bar.addView(logo, new LinearLayout.LayoutParams(dp(33), dp(33)));
    TextView brand = new TextView(this);
    brand.setText("YaoLink");
    brand.setTextSize(20);
    brand.setLetterSpacing(-.02f);
    brand.setTypeface(Typeface.DEFAULT_BOLD);
    brand.setTextColor(LIGHT);
    brand.setPadding(dp(9), 0, 0, 0);
    brand.setSingleLine();
    bar.addView(brand, new LinearLayout.LayoutParams(0, -2, 1));
    return bar;
  }

  private void pairingTitle(String title, String status, boolean ready) {
    TextView heading = new TextView(this);
    heading.setText(title);
    heading.setTextSize(25);
    heading.setTypeface(Typeface.DEFAULT_BOLD);
    heading.setTextColor(LIGHT);
    heading.setLineSpacing(dp(2), 1f);
    heading.setLetterSpacing(-.025f);
    heading.setAccessibilityHeading(true);
    TextView badge = new TextView(this);
    badge.setText(status);
    badge.setTextSize(12);
    badge.setTextColor(ready ? LIME : MUTED);
    badge.setBackground(shape(ready ? 0xff253826 : BUTTON, 24));
    badge.setPadding(dp(11), dp(7), dp(11), dp(7));
    int gap = dp(10);
    LinearLayout row = new LinearLayout(this) {
      @Override protected void onMeasure(int widthSpec, int heightSpec) {
        // Use actual text metrics including font scaling and badge padding.
        // If the pair won't fit, move the whole badge below the title.
        int natural = MeasureSpec.makeMeasureSpec(0, MeasureSpec.UNSPECIFIED);
        heading.measure(natural, natural);
        badge.measure(natural, natural);
        boolean stack = MeasureSpec.getMode(widthSpec) != MeasureSpec.UNSPECIFIED
            && PairingLayout.stack(MeasureSpec.getSize(widthSpec), heading.getMeasuredWidth(),
                badge.getMeasuredWidth(), gap);
        setOrientation(stack ? VERTICAL : HORIZONTAL);
        super.onMeasure(widthSpec, heightSpec);
      }
    };
    row.setGravity(Gravity.START | Gravity.CENTER_VERTICAL);
    row.setBaselineAligned(false);
    row.addView(heading, -2, -2);
    row.addView(new Space(this), gap, gap);
    row.addView(badge, -2, -2);
    add(body, row, 0);
  }

  private void add(LinearLayout parent, View view, int gap) {
    LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(-1, -2);
    lp.topMargin = dp(gap);
    parent.addView(view, lp);
  }

  private TextView line(LinearLayout parent, String text, int size, int color, boolean bold, int gap) {
    TextView v = new TextView(this);
    v.setText(text);
    v.setTextSize(size);
    v.setTextColor(color);
    v.setLineSpacing(dp(2), 1f);
    if (bold) v.setTypeface(Typeface.DEFAULT_BOLD);
    add(parent, v, gap);
    return v;
  }

  private LinearLayout card() {
    LinearLayout panel = new LinearLayout(this);
    panel.setOrientation(LinearLayout.VERTICAL);
    panel.setPadding(dp(18), dp(16), dp(18), dp(16));
    GradientDrawable bg = shape(CARD, 18);
    bg.setStroke(dp(1), EDGE);
    panel.setBackground(bg);
    add(body, panel, 16);
    return panel;
  }

  private void action(String text, boolean primary, Runnable run) {
    Button button = new Button(this);
    button.setText(text);
    button.setTypeface(Typeface.DEFAULT_BOLD);
    button.setTextSize(primary ? 16 : 15);
    button.setAllCaps(false);
    button.setMinHeight(dp(primary ? 52 : 48));
    button.setPadding(dp(10), dp(12), dp(10), dp(12));
    boolean destructive = text.startsWith("解除") || text.startsWith("确认解除");
    button.setTextColor(primary ? DARK : destructive ? WARN : LIGHT);
    button.setBackground(new RippleDrawable(ColorStateList.valueOf(0x38588559),
        shape(primary ? LIME : BUTTON, 13), null));
    button.setFilterTouchesWhenObscured(true);
    // A cancel button belongs to the operation displayed when it was drawn.
    Operation owner = active;
    button.setOnClickListener(v -> {
      if (active == owner && foreground && resumed && v.isAttachedToWindow() && v.hasWindowFocus()) run.run();
    });
    add(body, button, primary ? 22 : 10);
  }

  private void scan() {
    startActivityForResult(new Intent(this, Scan.class), 11);
  }

  private void draw() {
    body.removeAllViews();
    boolean pending = pendingPair != null;
    boolean paired = !broken && peer != null && vault.bound();
    boolean ready = paired && vault.lastCheck() >= 0;
    String status = broken ? "配对异常" : ready ? "已配对" : paired ? "待验证" : "未配对";
    String title = forgetting ? "解除解锁配对？" : pending ? "确认配对电脑"
        : pairedNow ? "完成配对" : "解锁配对";
    pairingTitle(title, status, ready);
    if (peer != null && !broken) {
      LinearLayout box = card();
      line(box, peer.host, 19, LIGHT, true, 0);
      line(box, peer.username, 15, MUTED, false, 5);
      if (pending) line(box, "电脑校验码  " + peer.shortPin(), 15, LIME, false, 10)
          .setTypeface(Typeface.MONOSPACE);
      else if (!phoneCode.isEmpty() && !forgetting)
        line(box, "手机校验码  " + phoneCode, 15, LIME, false, 10).setTypeface(Typeface.MONOSPACE);
    }
    if (!notice.isEmpty()) line(body, notice, 15, warn ? WARN : LIME, false, 14);
    if (active != null) {
      action("取消", false, this::onBackPressed);
    } else if (pairedNow) {
      help(vault.lastCheck() == 2 ? "在电脑上勾选「允许指纹登录」，核对上方的手机校验码。"
          : "可在电脑上核对上方的手机校验码。");
      action("完成", true, () -> complete("paired"));
    } else if (forgetting) {
      help("仅删除手机上的解锁密钥，其他遥控功能不受影响。请同时在电脑上撤销授权。");
      action("保留配对", true, () -> show("", false));
      action("确认解除配对", false, this::erase);
    } else if (broken) {
      help("无法读取配对，请先解除，再扫描电脑上的新配对码。");
      action("解除配对", false, this::forget);
    } else if (peer == null) {
      if (canAuthenticate()) {
        help("请扫描自己电脑上「电脑控制」中的解锁配对码。");
        action("扫描配对码", true, this::scan);
      } else biometricHelp();
    } else if (pending) {
      help("请核对电脑名称、账户和校验码，完全一致后再继续。");
      action("一致，验证指纹", true, this::enroll);
      action("取消", false, this::finish);
    } else {
      if (!canAuthenticate()) biometricHelp();
      else if (!ready) action("验证指纹并完成配对", true, this::completePairing);
      else if (vault.lastCheck() == 2) help("请在电脑上勾选「允许指纹登录」，核对手机校验码。");
      action("解除配对", false, this::forget);
    }
  }

  private void help(String text) { line(body, text, 14, MUTED, false, 14); }

  private boolean canAuthenticate() {
    BiometricManager bm = getSystemService(BiometricManager.class);
    return bm != null && bm.canAuthenticate(STRONG) == BiometricManager.BIOMETRIC_SUCCESS;
  }

  private void biometricHelp() {
    help("未检测到可用的强生物识别。请确认手机支持并已录入指纹，或稍后重试。");
    action("打开生物识别设置", false, () -> {
      try {
        startActivity(new Intent(Settings.ACTION_BIOMETRIC_ENROLL)
            .putExtra(Settings.EXTRA_BIOMETRIC_AUTHENTICATORS_ALLOWED, STRONG));
      } catch (ActivityNotFoundException e) { startActivity(new Intent(Settings.ACTION_SECURITY_SETTINGS)); }
    });
  }

  private void update(String message, boolean error) {
    notice = message;
    warn = error;
    draw();
    scroll.post(() -> scroll.scrollTo(0, 0));
  }

  private void show(String message, boolean error) {
    if (active != null) active.cancel();
    discardForm();
    update(message, error);
  }

  private void forget() {
    forgetting = true;
    update("", false);
  }

  private void erase() {
    try {
      vault.erase();
      peer = null;
      complete("removed");
    } catch (Exception e) { show("未能完全解除配对，请先在电脑上撤销授权。", true); }
  }

  @Override protected void onActivityResult(int r, int code, Intent data) {
    super.onActivityResult(r, code, data);
    if (r != 11 || isFinishing() || page != Page.SETTINGS) return;
    if (code != RESULT_OK || data == null || vault.bound()) { finish(); return; }
    byte[] secret = new byte[32];
    try {
      peer = Peer.parse(data.getStringExtra("qr"), secret);
      pendingPair = secret;
      update("", false);
    } catch (Exception e) {
      wipe(secret);
      show("无效的解锁配对码。请在本人电脑上重新生成。", true);
    } finally { data.removeExtra("qr"); }
  }

  private void enroll() {
    Operation op = new Operation();
    op.pairing = true;
    final byte[] secret = pendingPair;
    pendingPair = null;
    update("正在配对…", false);
    worker.execute(() -> {
      byte[] key = new byte[32];
      try {
        if (op.cancelled()) { wipe(key); return; }
        op.network();
        vault.prepare();
        int result = op.connect().pair(secret, vault.publicKey(), key);
        LocalLan paired = op.network();
        runOnUiThread(() -> {
          try {
            if (!op.current()) return;
            if (result != 0) { show("配对未完成。请在电脑端点击「重新配对」再扫码。", true); return; }
            vault.savePair(op.pc, key, paired.router(), paired.address());
            loadPhoneCode();
            op.cancel();
            if (resumed && hasWindowFocus()) completePairing();
            else show("请验证指纹以完成配对。", false);
          } catch (Exception e) {
            broken = vault.bound();
            show(broken ? "无法读取配对密钥，请先解除解锁配对，再在电脑端重新配对。" : PAIR_INTERRUPTED, true);
          } finally { wipe(key); }
        });
      } catch (Exception e) { wipe(key); op.error(e); }
      finally { wipe(secret); }
    });
  }

  private void startBoot() {
    Operation op = new Operation();
    op.waiting = true;
    waitIfSlow(op);
    long deadline = SystemClock.elapsedRealtime() + BootFlow.READY_MS;
    timers.postDelayed(() -> {
      if (op.current() && op.waiting && !op.confirming) complete("timeout");
    }, BootFlow.READY_MS);
    worker.execute(() -> {
      try {
        Operation.Startup startup = op.new Startup(vault.statusKey());
        int result = BootFlow.run(startup, deadline);
        if (result == BootFlow.CANCELLED) return;
        if (result == BootFlow.CHALLENGE) op.ready(true, startup.challenge, deadline);
        else runOnUiThread(() -> {
          if (!op.current()) return;
          if (result == BootFlow.TIMEOUT || SystemClock.elapsedRealtime() >= deadline)
            complete("timeout");
          else if (result == BootFlow.DESKTOP) desktop();
          else report(result);
        });
      } catch (Exception e) { op.error(e); }
    });
  }

  private void desktop() {
    vault.checked(0);
    complete(active.confirming ? "unlocked" : "already");
  }

  private void checkDesktop(Operation op) {
    op.confirming = op.waiting = true;
    long deadline = SystemClock.elapsedRealtime() + BootFlow.CONFIRM_MS;
    timers.postDelayed(() -> {
      if (op.current() && op.confirming) complete("unconfirmed");
    }, BootFlow.CONFIRM_MS);
    worker.execute(() -> {
      try {
        int result = BootFlow.confirm(op.new ReadOnly(vault.statusKey()), deadline);
        runOnUiThread(() -> {
          if (!op.current()) return;
          if (result == BootFlow.TIMEOUT || SystemClock.elapsedRealtime() >= deadline)
            complete("unconfirmed");
          else if (result == BootFlow.DESKTOP) desktop();
          else if (result != BootFlow.CANCELLED) report(result);
        });
      } catch (Exception e) { op.error(e); }
    });
  }

  private void completePairing() {
    Operation op = new Operation();
    update("正在配对…", false);
    worker.execute(() -> {
      try {
        Wire pending = op.connect();
        int result = pending.begin(Wire.CHECK, vault.statusKey());
        if (result == 1) op.ready(false, pending, Long.MAX_VALUE);
        else runOnUiThread(() -> { if (op.current()) report(result); });
      }
      catch (Exception e) { op.error(e); }
    });
  }

  private String problem(int code) {
    switch (code) {
      case 2: return "请在电脑上勾选「允许指纹登录」，核对手机校验码。";
      case 3: return "配对或签名无效。请核对电脑端的解锁配对。";
      case 4: return "登录状态已变化。请确认电脑进入登录界面后重新发起。";
      case 5: return "请求仍在处理或过于频繁。每次至少间隔 15 秒，5 分钟内最多 3 次。";
      case 6: return "电脑无法处理本地凭据。请检查电脑端，必要时先暂停登录再启用。";
      default: return "电脑没有确认本次请求，请检查两端版本和服务状态。";
    }
  }

  private void report(int result) {
    if (result == 2 && vault.lastCheck() >= 0) vault.checked(2);
    if (page == Page.SETTINGS) show(problem(result), true);
    else if (active.confirming) complete("unconfirmed");
    else if (result == 2) complete("disabled");
    else if (result == 3) complete("unpaired");
    else if (result == 5) complete("busy");
    else complete("error");
  }

  private static final class WakeProblem extends Exception {}

  // One foreground operation per tap. A cancelled operation cannot attach
  // another socket, display a delayed prompt or reuse an approved signature.
  private final class Operation {
    final Peer pc = peer;
    final CountDownLatch stopped = new CountDownLatch(1);
    boolean waiting, pairing, confirming;
    volatile boolean submitting;
    CancellationSignal signal;
    private Wire wire;
    private LocalLan lan;

    private LocalLan network() throws LocalLan.Blocked {
      if (cancelled()) throw new LocalLan.Blocked("本次操作已取消。");
      boolean first = lan == null;
      if (first) lan = LocalLan.pick(getSystemService(ConnectivityManager.class), pc);
      else lan.verify();
      if (!pairing && (!vault.bound() || !vault.address().equals(lan.address())
          || !vault.router().equals(lan.router()) || pc.prefix != lan.prefix()))
        throw new LocalLan.Blocked("address", "手机地址或网关与配对时不同，请检查家庭 Wi-Fi 的地址分配。");
      return lan;
    }

    Operation() { active = this; }
    boolean current() { return active == this && foreground && !isFinishing() && !isDestroyed(); }
    boolean cancelled() { return stopped.getCount() == 0; }

    Wire connect() throws Exception {
      LocalLan route = network();
      synchronized (this) {
        if (cancelled()) throw new java.io.IOException();
        if (wire != null) wire.close();
        wire = new Wire(pc, route);
        return wire;
      }
    }

    void cancel() {
      if (active != this) return;
      active = null;
      getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
      stopped.countDown();
      if (signal != null) signal.cancel();
      synchronized (this) { if (wire != null) wire.close(); }
    }

    void wake() throws Exception {
      if (cancelled()) return;
      if (pairing || !vault.bound() || vault.lastCheck() < 0
          || !pc.metadata.equals(vault.peer().metadata))
        throw new WakeProblem();
      vault.checkIdentity();
      LocalLan route = network();
      if (!cancelled()) Wake.send(route, pc);
    }

    void error(Exception e) {
      runOnUiThread(() -> {
        if (!current()) return;
        if (page != Page.SETTINGS) {
          if (confirming || submitting) complete("unconfirmed");
          else if (e instanceof LocalLan.Blocked) complete(((LocalLan.Blocked) e).outcome);
          else if (e instanceof WakeProblem || e instanceof GeneralSecurityException
              || e instanceof java.security.ProviderException) complete("unpaired");
          else complete("error");
          return;
        }
        String message;
        if (e instanceof LocalLan.Blocked) message = e.getMessage();
        else if (e instanceof SSLException || e instanceof java.security.cert.CertificateException)
          message = "电脑身份验证未通过。请核对配对及两端日期，不会继续登录。";
        else if (e instanceof GeneralSecurityException || e instanceof java.security.ProviderException)
          message = "设备密钥不可用。请确认支持硬件保护的强生物识别，必要时重新配对。";
        else if (pairing) message = PAIR_INTERRUPTED;
        else message = "连接未完成。请核对电脑端版本、网络和服务，再手动重试。";
        show(message, true);
      });
    }

    class ReadOnly implements BootFlow.Watch {
      final SecretKey key;
      ReadOnly(SecretKey key) { this.key = key; }
      public long now() { return SystemClock.elapsedRealtime(); }
      public boolean cancelled() { return Operation.this.cancelled(); }
      public int status() throws Exception { return connect().status(key); }
      public void sleep(long ms) throws Exception { stopped.await(ms, TimeUnit.MILLISECONDS); }
      public void progress(int state, int left) { /* Keep transient probes off the UI. */ }
    }

    final class Startup extends ReadOnly implements BootFlow.IO {
      Wire challenge;
      Startup(SecretKey key) { super(key); }
      public void wake() throws Exception { Operation.this.wake(); }
      public int begin() throws Exception {
        challenge = connect();
        return challenge.begin(Wire.UNLOCK, key);
      }
    }

    void ready(boolean login, Wire pending, long deadline) throws Exception {
      if (cancelled()) return;
      if (!canAuthenticate()) {
        runOnUiThread(() -> authEnd("biometric"));
        return;
      }
      javax.crypto.Cipher decryptor = vault.decryptor();
      runOnUiThread(() -> {
        if (!current()) return;
        if (SystemClock.elapsedRealtime() >= deadline) { authEnd("timeout"); return; }
        if (!resumed || !hasWindowFocus() || getSystemService(KeyguardManager.class).isDeviceLocked()) {
          authEnd("cancelled");
          return;
        }
        waiting = false;
        // The startup deadline and delayed bar belong to the pre-prompt phase.
        timers.removeCallbacksAndMessages(null);
        getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        if (waitBar != null) waitBar.setVisibility(View.GONE);
        if (pending.biometricMillis() <= 0) { authEnd("biometric"); return; }
        try { prompt(login, pending, decryptor); } catch (Exception e) { error(e); }
      });
    }

    void authEnd(String outcome) {
      if (!current()) return;
      if (page != Page.SETTINGS) complete(outcome);
      else if ("cancelled".equals(outcome)) show("验证已取消。", false);
      else show("指纹验证未完成，请重试。", true);
    }

    void prompt(boolean login, Wire pending, javax.crypto.Cipher decryptor) throws Exception {
      signal = new CancellationSignal();
      timers.postDelayed(() -> {
        if (current() && signal != null) authEnd("biometric");
      }, pending.biometricMillis());
      BiometricPrompt prompt = new BiometricPrompt.Builder(Main.this)
          .setTitle(login ? "确认登录这台电脑" : "确认配对")
          .setSubtitle(pc.host + "  ·  " + pc.username)
          .setDescription(login ? "仅授权本次 Windows 登录。" : "本次只验证连接，不会登录 Windows。")
          .setAllowedAuthenticators(STRONG)
          .setConfirmationRequired(true)
          .setNegativeButton("取消", getMainExecutor(),
              (d, i) -> { if (signal != null) authEnd("cancelled"); })
          .build();
      prompt.authenticate(new BiometricPrompt.CryptoObject(decryptor), signal, getMainExecutor(),
          new BiometricPrompt.AuthenticationCallback() {
            @Override public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult r) {
              if (!current() || signal == null) return;
              signal = null;
              if (pending.biometricMillis() <= 0) { authEnd("biometric"); return; }
              try {
                if (!resumed || getSystemService(KeyguardManager.class).isDeviceLocked()
                    || r.getCryptoObject() == null || r.getCryptoObject().getCipher() != decryptor)
                  throw new GeneralSecurityException();
                if (login) {
                  // A delayed server reply must remain cancellable before confirmation starts.
                  waiting = true;
                  cancelWait.setText("关闭");
                  waitIfSlow(Operation.this);
                }
                worker.execute(() -> {
                  byte[] part = null, signature = null;
                  try {
                    if (cancelled()) return;
                    part = pending.unwrap(decryptor);
                    if (cancelled()) return;
                    Signature signer = vault.signer();
                    signer.update(pending.signingInput());
                    signer.update(part);
                    signature = signer.sign();
                    submitting = login;
                    if (cancelled()) return;
                    int result = pending.finish(signature, part);
                    runOnUiThread(() -> {
                      if (!current()) return;
                      if (!login && result >= 0 && result <= 2) {
                        vault.checked(result);
                        pairedNow = true;
                        show("", false);
                      } else if (login && result == 0) {
                        vault.checked(1);
                        checkDesktop(Operation.this);
                      } else report(result);
                    });
                  } catch (Exception e) { error(e); }
                  finally { wipe(part); wipe(signature); }
                });
              } catch (Exception e) { error(e); }
            }
            @Override public void onAuthenticationError(int code, CharSequence text) {
              if (signal == null) return;
              authEnd(code == BiometricPrompt.BIOMETRIC_ERROR_USER_CANCELED ||
                  code == BiometricPrompt.BIOMETRIC_ERROR_CANCELED ? "cancelled" : "biometric");
            }
          });
    }
  }
}

// Pixel measurements after the window's safe insets have been applied.
final class PairingLayout {
  static int gutter(int width, float density) {
    int side = Math.max(Math.round(16 * density), Math.min(Math.round(28 * density), Math.round(width * .055f)));
    return Math.max((width - Math.round(451 * density)) / 2, side);
  }

  static boolean stack(int available, int title, int badge, int gap) {
    return title + gap + badge > available;
  }
}

// No Android dependencies. A task restore, a repeated focus event, and
// an ambiguous request must never issue a network operation.
final class QuickTap {
  enum Page { SETTINGS, BOOT, DISCARD }
  final Page page;
  private boolean consumed;

  QuickTap(boolean boot, boolean obsolete, boolean restored, boolean wasQuick, boolean history) {
    if (history || obsolete || (restored && (wasQuick || boot))) page = Page.DISCARD;
    else page = boot ? Page.BOOT : Page.SETTINGS;
  }

  boolean consume(boolean resumed, boolean focused) {
    if (consumed || !resumed || !focused || page == Page.SETTINGS || page == Page.DISCARD) return false;
    consumed = true;
    return true;
  }

  String interrupted(boolean submitted) {
    return submitted ? "unconfirmed" : "cancelled";
  }
}

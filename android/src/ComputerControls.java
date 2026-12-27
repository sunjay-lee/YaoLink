package cn.yaolink.lan;

import android.app.KeyguardManager;
import android.content.Intent;
import android.hardware.biometrics.BiometricPrompt;
import android.os.*;
import org.json.JSONObject;
import static cn.yaolink.lan.PowerRequest.*;

// UI navigation lives in local assets. Only a fresh, native, target-bound
// system prompt can turn a session or shutdown ticket into a confirmation.
final class ComputerControls {
  private final Main app;
  private final Handler main = new Handler(Looper.getMainLooper());
  private long touched;
  // Capture the exact bridge argument as an operation token. A cancellation
  // must make stale completions harmless even if a page reuses the same ID.
  private volatile String session;
  private PowerRequest approving;
  static final int QUICK = 371;
  private CancellationSignal signal;
  private boolean busy;

  ComputerControls(Main app) { this.app = app; }

  private boolean visible() {
    return app.foreground && !app.gone && !app.isFinishing() && !app.isDestroyed()
        && !app.getSystemService(KeyguardManager.class).isDeviceLocked();
  }

  void gesture() { touched = SystemClock.elapsedRealtime(); }

  private boolean takeGesture() {
    long stamp = touched;
    touched = 0;
    return stamp != 0 && SystemClock.elapsedRealtime() - stamp < 1800
        && visible() && app.hasWindowFocus() && (Main.ROOT + "phone.html").equals(app.web.getUrl());
  }

  void launch(boolean boot) {
    if (busy || Build.VERSION.SDK_INT < 30 || !takeGesture()) {
      app.notification("请返回 YaoLink 后再点一次。");
      return;
    }
    // Never accept a login target or credentials from the page.
    Intent intent = new Intent(app, cn.yaolink.unlock.Main.class).putExtra("startBoot", boot);
    app.startActivityForResult(intent, QUICK);
  }

  private static String reason(Exception e, String fallback) {
    if (e instanceof Refused) return e.getMessage();
    String tls = SecureLink.tlsIssue(e);
    return tls != null ? tls : fallback;
  }

  void request(String id, String ip, String action, int delay) {
    if (id == null || !id.matches("[0-9]{1,16}")) return;
    SecureLink server = app.link;
    if (busy || !takeGesture() || server == null || !server.host.equals(ip)
        || !(LOCK.equals(action) || SLEEP.equals(action) || SHUTDOWN.equals(action))
        || !(delay == 0 || (SHUTDOWN.equals(action) && delay == 30))) {
      app.reply(id, 409, "请核对当前连接，再点一次。");
      return;
    }
    busy = true;
    session = id;
    app.pool.execute(() -> {
      try {
        // The JavaScript capability flags only control rendering. In particular
        // never send a lock/sleep prepare to a 3.1.5, shutdown-only server.
        JSONObject state = PowerRequest.state(server);
        if (!allows(state, action))
          throw new Refused(SHUTDOWN.equals(action) ? "请在电脑端开启「远程关机」。"
              : "请在电脑端开启「锁定与睡眠」。");
        if (!app.foreground || app.link != server || session != id)
          throw new Refused("连接已变更，请重试。");
        PowerRequest job = PowerRequest.prepare(server, action, delay, state);
        main.post(() -> {
          if (session != id || app.gone) {
            cancel(job);
            return;
          }
          authenticate(job, id);
        });
      } catch (Exception e) {
        main.post(() -> {
          if (session == id) finish(id, 409, reason(e, "电脑未响应，请检查电脑和网络。"));
        });
      }
    });
  }

  // Abandon a prompt or pending preparation, never retry an in-flight submit.
  void stop(String id) {
    if (id == null || !id.equals(session)) return;
    PowerRequest job = approving;
    CancellationSignal running = signal;
    finish(id, 409, "已取消操作。");
    if (running != null) running.cancel();
    if (job != null) cancel(job);
  }

  private void cancel(PowerRequest job) {
    if (!app.gone && job.valid(app.link)) app.pool.execute(() -> {
      try { job.submit(false); } catch (Exception ignored) {}
    });
  }

  private void finish(String id, int code, String result) {
    busy = false;
    signal = null;
    approving = null;
    session = null;
    if (!app.gone) app.reply(id, code, result);
  }

  @SuppressWarnings("deprecation")
  private void authenticate(PowerRequest job, String id) {
    approving = job;
    KeyguardManager guard = app.getSystemService(KeyguardManager.class);
    if (!visible() || !job.valid(app.link) || !guard.isDeviceSecure()) {
      cancel(job);
      finish(id, 409, !guard.isDeviceSecure() ? "请先为手机设置安全锁屏" : "请求已失效，请重新发起");
      return;
    }
    String title, hint;
    if (LOCK.equals(job.action)) {
      title = "验证后立即锁定电脑";
      hint = "本次只锁定 Windows，应用会继续运行。";
    } else if (SLEEP.equals(job.action)) {
      title = "验证后立即让电脑睡眠";
      hint = "电脑会暂时离线。请先保存工作，确认可在本机或通过网卡唤醒。";
    } else {
      title = job.delay == 0 ? "验证后立即关机" : "验证后 30 秒关机";
      hint = job.delay == 0 ? "请先保存文档，立即关机无法撤销。"
          : "请先保存文档。电脑独立计时，手机切到后台仍会关机。倒计时内可在手机或电脑上取消。";
    }
    try {
      signal = new CancellationSignal();
      BiometricPrompt prompt = new BiometricPrompt.Builder(app)
          .setTitle(title)
          .setSubtitle(job.host + "  ·  " + job.server.host)
          .setDescription(hint)
          .setConfirmationRequired(true)
          .setDeviceCredentialAllowed(true)
          .build();
      prompt.authenticate(signal, app.getMainExecutor(), new BiometricPrompt.AuthenticationCallback() {
        @Override public void onAuthenticationError(int code, CharSequence message) {
          if (approving != job) return;
          cancel(job);
          finish(id, 403, "未通过验证，未提交操作。");
        }
        @Override public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
          if (approving != job) return;
          signal = null;
          // Some system credential screens return before Activity.onResume.
          submit(job, id, 10);
        }
      });
    } catch (Exception e) {
      cancel(job);
      finish(id, 403, "无法使用系统身份验证，未提交操作。");
    }
  }

  private void submit(PowerRequest job, String id, int resumes) {
    if (approving != job) return;
    if (!app.foreground && resumes > 0 && !app.gone) {
      main.postDelayed(() -> submit(job, id, resumes - 1), 100);
      return;
    }
    if (!visible() || !job.valid(app.link)) {
      cancel(job);
      finish(id, 409, "连接或页面已变更，未提交操作。");
      return;
    }
    approving = null;
    session = null;
    app.pool.execute(() -> {
      try {
        if (app.gone || !app.foreground || !job.valid(app.link))
          throw new Refused("连接已变化，未提交操作。");
        JSONObject result = job.submit(true);
        String value = result.toString();
        main.post(() -> finish(id, 200, value));
      } catch (Exception e) {
        main.post(() -> finish(id, e instanceof Refused ? 409 : 503,
            reason(e, "连接中断，操作结果未知。请先查看电脑。")));
      }
    });
  }

  void destroy() {
    if (signal != null) signal.cancel();
    approving = null;
    session = null;
    main.removeCallbacksAndMessages(null);
  }
}

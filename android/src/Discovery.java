package cn.yaolink.lan;

import android.content.Context;
import android.net.nsd.*;
import android.os.*;
import java.net.Inet4Address;
import java.util.function.Consumer;

@SuppressWarnings("deprecation")
final class Discovery implements NsdManager.DiscoveryListener {
  final NsdManager manager;
  final Handler handler = new Handler(Looper.getMainLooper());
  final String name;
  final Consumer<String> callback;
  volatile boolean done;

  Discovery(Context c, String pin, Consumer<String> cb) {
    manager = (NsdManager) c.getSystemService(Context.NSD_SERVICE);
    name = "YaoLink-" + pin.substring(0, 12);
    callback = cb;
  }

  void start() {
    try {
      manager.discoverServices("_yaolink._tcp.", NsdManager.PROTOCOL_DNS_SD, this);
      handler.postDelayed(this::stop, 5000);
    } catch (Exception e) {
      done = true;
    }
  }

  void stop() {
    if (!done) {
      done = true;
      try {
        manager.stopServiceDiscovery(this);
      } catch (Exception ignored) {
      }
    }
  }

  public void onDiscoveryStarted(String t) {}

  public void onDiscoveryStopped(String t) {
    done = true;
  }

  public void onStartDiscoveryFailed(String t, int e) {
    stop();
  }

  public void onStopDiscoveryFailed(String t, int e) {
    done = true;
  }

  public void onServiceLost(NsdServiceInfo i) {}

  public void onServiceFound(NsdServiceInfo i) {
    if (done || !name.equalsIgnoreCase(i.getServiceName())) return;
    try {
      manager.resolveService(
          i,
          new NsdManager.ResolveListener() {
            public void onResolveFailed(NsdServiceInfo i, int e) {}

            public void onServiceResolved(NsdServiceInfo resolved) {
              if (!done
                  && resolved.getPort() == 39822
                  && resolved.getHost() instanceof Inet4Address
                  && resolved.getHost().isSiteLocalAddress()) {
                callback.accept(resolved.getHost().getHostAddress());
                stop();
              }
            }
          });
    } catch (Exception ignored) {
    }
  }
}

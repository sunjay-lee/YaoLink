package android.net;

import android.os.Build;
import java.net.InetAddress;

public final class RouteInfo {
  public static final int RTN_UNICAST = 1, RTN_UNREACHABLE = 7, RTN_THROW = 9;
  private final String iface;
  private final LinkAddress dst;
  private final InetAddress gateway;
  private final int type;

  RouteInfo(String iface, LinkAddress dst, InetAddress gateway, int type) {
    this.iface = iface;
    this.dst = dst;
    this.gateway = gateway;
    this.type = type;
  }
  public int getType() {
    if (Build.VERSION.SDK_INT < 33) throw new AssertionError("route type unavailable before API 33");
    return type;
  }
  public LinkAddress getDestination() { return dst; }
  public String getInterface() { return iface; }
  public boolean hasGateway() { return gateway != null; }
  public InetAddress getGateway() { return gateway; }
}

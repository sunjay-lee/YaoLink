package android.net;

import java.util.*;

public final class LinkProperties {
  private final String iface;
  private final LinkAddress source;
  private final List<RouteInfo> routes = new ArrayList<>();

  public LinkProperties(String iface, String ip, int bits) throws Exception {
    this.iface = iface;
    source = new LinkAddress(ip, bits);
  }
  public String getInterfaceName() { return iface; }
  public List<LinkAddress> getLinkAddresses() { return Collections.singletonList(source); }
  public List<RouteInfo> getRoutes() { return routes; }
  public void route(String dst, int bits, String gateway, int type) throws Exception {
    routes.add(new RouteInfo(iface, new LinkAddress(dst, bits),
        gateway == null ? null : new LinkAddress(gateway, 32).getAddress(), type));
  }
}

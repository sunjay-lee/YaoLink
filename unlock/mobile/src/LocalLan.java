package cn.yaolink.unlock;

import android.net.ConnectivityManager;
import android.net.LinkAddress;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.RouteInfo;
import android.os.Build;
import java.io.IOException;
import java.net.DatagramSocket;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.SocketTimeoutException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

// One instance per user operation. The selected network cannot roll over to
// cellular or another Wi-Fi. No SSID, BSSID, location or scan access is used.
final class LocalLan implements Wire.Binding {
  static final class Blocked extends IOException {
    private static final long serialVersionUID = 1L;
    final String outcome;
    Blocked(String message) { this("offline", message); }
    Blocked(String outcome, String message) { super(message); this.outcome = outcome; }
  }

  private static Blocked vpnBlocked() {
    return new Blocked("vpn", "请在 VPN 中允许局域网访问，或将 YaoLink 设为分应用直连。");
  }

  private static Blocked changed() {
    return new Blocked("changed", "网络已切换，请在 Wi-Fi 稳定后重试。");
  }

  private final ConnectivityManager manager;
  private final Network network;
  private final LanPolicy.Selection selection;
  private final Peer peer;
  private final byte[] mac;
  private boolean stopped;

  private LocalLan(ConnectivityManager cm, Peer pc, Network net, LanPolicy.Selection selected) {
    manager = cm;
    peer = pc;
    mac = pc.mac.clone();
    network = net;
    selection = selected;
  }

  public String address() { return selection.source.getHostAddress(); }
  // Only share the already selected physical Wi-Fi with the in-app
  // display request. A later default network must never replace it.
  Network displayNetwork() { return network; }
  public String subnet() { return selection.subnet; }
  public int prefix() { return selection.bits; }
  public String interfaceName() { return selection.iface; }
  public boolean vpnVisible() { return selection.vpnVisible; }
  public boolean defaultVpn() { return selection.defaultVpn; }
  public String summary() {
    return "Wi-Fi 直连 · " + interfaceName() + " · " + address() + "/" + prefix()
        + (defaultVpn() ? " · VPN 已分流" : vpnVisible() ? " · 与 VPN 共存" : "");
  }
  // A changed gateway is a reason to stop. A matching IP alone cannot
  // authenticate a particular home network.
  public String router() { return selection.router; }

  // A VPN may report the transports of the networks underneath it. Reject
  // mixed transports even if Wi-Fi happens to be one of them.
  private static boolean wifiOnly(NetworkCapabilities caps) {
    return caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
        && !caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)
        && !caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
        && !caps.hasTransport(NetworkCapabilities.TRANSPORT_BLUETOOTH)
        && !caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI_AWARE)
        && !caps.hasTransport(NetworkCapabilities.TRANSPORT_LOWPAN)
        && (Build.VERSION.SDK_INT < 31 || !caps.hasTransport(NetworkCapabilities.TRANSPORT_USB))
        && (Build.VERSION.SDK_INT < 34 || !caps.hasTransport(NetworkCapabilities.TRANSPORT_THREAD))
        && (Build.VERSION.SDK_INT < 35 || !caps.hasTransport(NetworkCapabilities.TRANSPORT_SATELLITE));
  }

  @SuppressWarnings("deprecation")
  static LocalLan pick(ConnectivityManager cm, Peer pc) throws Blocked {
    if (pc == null || !LanPolicy.validMac(pc.mac) || pc.broadcast == null)
      throw new Blocked("缺少有效的有线网卡信息，请重新扫码。");
    try {
      Network active = cm == null ? null : cm.getActiveNetwork();
      if (active == null) throw new Blocked("请连接电脑所在的 Wi-Fi，并将其设为当前网络。");
      Network[] all = cm.getAllNetworks();
      List<LanPolicy.Link> links = new ArrayList<>();
      boolean activeVpn = false, visibleWifi = false;
      for (Network net : all) {
        NetworkCapabilities caps = cm.getNetworkCapabilities(net);
        if (caps == null) throw changed();
        boolean vpn = caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN);
        boolean wifi = wifiOnly(caps);
        boolean cell = caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR);
        boolean trusted = vpn != caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
            && caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_TRUSTED)
            && caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_RESTRICTED)
            && !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_CAPTIVE_PORTAL)
            && !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_WIFI_P2P);
        LanPolicy.Link link = new LanPolicy.Link(net.getNetworkHandle(), wifi, vpn, cell, trusted);
        links.add(link);
        if (vpn && net.equals(active)) activeVpn = true;
        if (!vpn && wifi && trusted) visibleWifi = true;
        // Read the active VPN's routes independently of its transport labels.
        // On older versions we count every matching route as a capture.
        if (!trusted || (vpn ? !net.equals(active) : !wifi)) continue;
        LinkProperties lp = cm.getLinkProperties(net);
        if (lp == null) throw vpn ? vpnBlocked() : changed();
        link.iface = lp.getInterfaceName();
        for (LinkAddress a : lp.getLinkAddresses()) link.addAddress(a.getAddress(), a.getPrefixLength());
        for (RouteInfo r : lp.getRoutes()) {
          boolean unicast = Build.VERSION.SDK_INT < 33 || r.getType() == RouteInfo.RTN_UNICAST;
          boolean excluded = Build.VERSION.SDK_INT >= 33 && r.getType() == RouteInfo.RTN_THROW;
          link.routes.add(new LanPolicy.Route(r.getDestination().getAddress(),
              r.getDestination().getPrefixLength(), r.getInterface(),
              r.hasGateway() ? r.getGateway() : null, unicast, excluded));
        }
      }
      LanPolicy.Decision decision = LanPolicy.select(links, active.getNetworkHandle(), pc.ip, pc.broadcast, pc.prefix);
      if (!active.equals(cm.getActiveNetwork())) throw changed();
      if (activeVpn && !visibleWifi)
        throw new Blocked("wifivpn", "未找到可用的 Wi-Fi。请连接家庭 Wi-Fi，并确认 VPN 允许 YaoLink 直连。");
      if (decision.vpnBlocked) throw vpnBlocked();
      LanPolicy.Selection selected = decision.selected;
      if (selected == null)
        throw new Blocked("请连接电脑所在的 Wi-Fi，确认手机与电脑在同一子网。");
      for (Network net : all)
        if (selected.id == net.getNetworkHandle()) return new LocalLan(cm, pc, net, selected);
      throw changed();
    } catch (RuntimeException e) {
      throw new Blocked("networkdenied", "无法确认 Wi-Fi 直连，请检查本地网络权限。");
    }
  }

  @Override public synchronized void verify() throws Blocked {
    if (stopped) throw changed();
    try {
      LocalLan now = pick(manager, peer);
      if (!network.equals(now.network) || !selection.same(now.selection) || !Arrays.equals(mac, now.mac))
        throw changed();
    } catch (Blocked e) {
      stopped = true;
      throw e;
    }
  }

  // The host may have no ARP entry while asleep or may have started
  // networking before the login service. Do not turn any other error
  // (especially permissions or network-unreachable) into a wake attempt.
  @Override public int unavailable(IOException error) throws Blocked {
    Throwable cause = error;
    for (int i = 0; cause != null && i < 5; i++, cause = cause.getCause()) {
      if (cause instanceof SecurityException) throw denied();
      if (!(cause instanceof android.system.ErrnoException)) continue;
      int code = ((android.system.ErrnoException) cause).errno;
      if (code == android.system.OsConstants.EACCES || code == android.system.OsConstants.EPERM)
        throw denied();
      if (code == android.system.OsConstants.ENETUNREACH) {
        if (defaultVpn()) throw vpnBlocked();
        throw changed();
      }
      if (code == android.system.OsConstants.ECONNREFUSED) return -4;
      if (code == android.system.OsConstants.EHOSTUNREACH
          || code == android.system.OsConstants.ETIMEDOUT) return -1;
      return 0;
    }
    return error instanceof SocketTimeoutException && cause == null ? -1 : 0;
  }

  synchronized Blocked denied() {
    stopped = true;
    if (defaultVpn()) return new Blocked("vpndenied", "系统禁止直连。请检查 VPN 分应用设置和本地网络权限。");
    return new Blocked("networkdenied", "系统未允许 Wi-Fi 直连，请检查本地网络权限。");
  }

  private void verifyTarget(Peer pc) throws Blocked {
    if (peer != pc || !selection.peer.equals(pc.ip) || !selection.broadcast.equals(pc.broadcast)
        || !Arrays.equals(mac, pc.mac)) throw new Blocked("目标电脑已改变，请重新确认。");
    verify();
  }

  @Override public void bind(Socket socket, Peer pc) throws Blocked {
    verifyTarget(pc);
    try {
      network.bindSocket(socket);
      socket.bind(new InetSocketAddress(selection.source, 0));
    } catch (IOException | SecurityException e) {
      throw denied();
    }
    if (socket.isClosed() || !socket.isBound() || socket.isConnected() || socket.getLocalPort() <= 0
        || !selection.source.equals(socket.getLocalAddress())) throw denied();
    verifyTarget(pc);
  }

  @Override public void verifyConnected(Socket socket, Peer pc) throws Blocked {
    verifyTarget(pc);
    if (socket.isClosed() || !socket.isBound() || !socket.isConnected() || socket.getLocalPort() <= 0
        || !selection.source.equals(socket.getLocalAddress())
        || !selection.peer.equals(socket.getInetAddress()) || socket.getPort() != Wire.PORT)
      throw denied();
  }

  void bind(DatagramSocket socket, Peer pc) throws Blocked {
    verifyTarget(pc);
    try {
      network.bindSocket(socket);
      socket.bind(new InetSocketAddress(selection.source, 0));
    } catch (IOException | SecurityException e) {
      throw denied();
    }
    verifyDatagram(socket, pc);
  }

  void verifyDatagram(DatagramSocket socket, Peer pc) throws Blocked {
    verifyTarget(pc);
    if (socket.isClosed() || !socket.isBound() || socket.isConnected() || socket.getLocalPort() <= 0
        || !selection.source.equals(socket.getLocalAddress())) throw denied();
  }
}

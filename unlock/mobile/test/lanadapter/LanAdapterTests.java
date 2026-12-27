package cn.yaolink.unlock;

import android.net.*;
import android.os.Build;
import java.net.*;
import java.io.IOException;
import android.system.ErrnoException;
import static android.system.OsConstants.*;
import static android.net.NetworkCapabilities.*;
import static android.net.RouteInfo.*;

// Exercise the production Android adapter with independent VPN and Wi-Fi snapshots.
// The sockets record local binds only. No DNS lookup, connect or packet delivery.
public final class LanAdapterTests {
  private static int checks;
  private static void expect(boolean ok, String reason) {
    if (!ok) throw new AssertionError(reason);
    ++checks;
  }

  interface Action { void run() throws Exception; }
  static LocalLan.Blocked blocked(Action action, String reason) throws Exception {
    try { action.run(); }
    catch (LocalLan.Blocked e) { ++checks; return e; }
    throw new AssertionError(reason);
  }

  static final class Tcp extends Socket {
    InetSocketAddress local;
    @Override public void bind(SocketAddress a) { local = (InetSocketAddress) a; }
    @Override public boolean isBound() { return local != null; }
    @Override public InetAddress getLocalAddress() { return local.getAddress(); }
    @Override public int getLocalPort() { return 45678; }
  }

  static final class Udp extends DatagramSocket {
    InetSocketAddress local;
    Udp() throws SocketException { super((SocketAddress) null); }
    @Override public void bind(SocketAddress a) { local = (InetSocketAddress) a; }
    @Override public boolean isBound() { return local != null; }
    @Override public InetAddress getLocalAddress() { return local.getAddress(); }
    @Override public int getLocalPort() { return 45679; }
    @Override public void send(DatagramPacket p) { throw new AssertionError("unexpected send"); }
  }

  static void cases(int api, Peer pc) throws Exception {
    Build.VERSION.SDK_INT = api;
    LinkProperties home = new LinkProperties("wlan0", "192.168.1.19", 24);
    home.route("192.168.1.0", 24, null, RTN_UNICAST);
    home.route("0.0.0.0", 0, "192.168.1.1", RTN_UNICAST);
    Network wifi = new Network(1, home, TRANSPORT_WIFI);
    ConnectivityManager cm = new ConnectivityManager();
    cm.active = wifi;
    cm.all = new Network[]{wifi};
    LocalLan plain = LocalLan.pick(cm, pc);
    expect(!plain.vpnVisible() && plain.displayNetwork() == wifi, "plain Wi-Fi");

    LinkProperties tun = new LinkProperties("tun0", "10.8.0.2", 32);
    tun.route("203.0.113.0", 24, null, RTN_UNICAST);
    Network vpn = new Network(2, tun, TRANSPORT_VPN);
    cm.active = vpn;
    cm.all = new Network[]{vpn, wifi};
    blocked(plain::verify, "default changed");
    LocalLan split = LocalLan.pick(cm, pc);
    expect(split.defaultVpn() && split.displayNetwork() == wifi, "VPN-only transport with split routes");
    expect(split.router().equals("192.168.1.1") && split.address().equals("192.168.1.19"), "physical tuple");
    try (Tcp tcp = new Tcp(); Udp udp = new Udp()) {
      split.bind(tcp, pc);
      split.bind(udp, pc);
      InetAddress src = home.getLinkAddresses().get(0).getAddress();
      expect(wifi.tcp == tcp && src.equals(tcp.getLocalAddress()), "TCP pinned to physical network");
      expect(wifi.udp == udp && src.equals(udp.getLocalAddress()), "UDP pinned to physical network");
      cm.all = new Network[]{vpn, new Network(3, home, TRANSPORT_WIFI)};
      blocked(() -> split.verifyDatagram(udp, pc), "physical network replaced");
      cm.all = new Network[]{vpn, wifi};
      blocked(split::verify, "operation remains stopped");
    }

    for (int code : new int[]{EACCES, EPERM, ENETUNREACH}) {
      LocalLan route = LocalLan.pick(cm, pc);
      LocalLan.Blocked denial = blocked(() -> route.unavailable(
          new IOException(new ErrnoException("connect", code))), "policy failure cannot trigger wake");
      expect((code == ENETUNREACH ? "vpn" : "vpndenied").equals(denial.outcome), "policy detail");
    }
    LocalLan probe = LocalLan.pick(cm, pc);
    expect(probe.unavailable(new IOException(new ErrnoException("connect", ETIMEDOUT))) == -1,
        "timeout remains eligible for wake");
    expect(probe.unavailable(new IOException(new ErrnoException("connect", ECONNREFUSED))) == -4,
        "refusal retains service-starting semantics");
    expect(probe.unavailable(new IOException("unknown")) == 0, "unknown never triggers wake");

    wifi.denied = true;
    try (Tcp tcp = new Tcp(); Udp udp = new Udp()) {
      LocalLan.Blocked tcpError = blocked(() -> LocalLan.pick(cm, pc).bind(tcp, pc), "TCP denied");
      LocalLan.Blocked udpError = blocked(() -> LocalLan.pick(cm, pc).bind(udp, pc), "UDP denied");
      expect("vpndenied".equals(tcpError.outcome) && "vpndenied".equals(udpError.outcome),
          "VPN denied Wi-Fi access");
      expect(!tcp.isBound() && !udp.isBound() && vpn.tcp == null && vpn.udp == null, "no fallback");
      cm.active = wifi;
      LocalLan.Blocked plainError = blocked(() -> LocalLan.pick(cm, pc).bind(tcp, pc), "Wi-Fi denied");
      expect("networkdenied".equals(plainError.outcome), "do not blame a passive VPN");
      cm.active = vpn;
    }
    wifi.denied = false;
    LocalLan before = LocalLan.pick(cm, pc);
    tun.route("0.0.0.0", 0, null, RTN_UNICAST);
    blocked(before::verify, "VPN now captures LAN");
    LocalLan.Blocked capture = blocked(() -> LocalLan.pick(cm, pc), "full tunnel");
    expect("vpn".equals(capture.outcome), "full tunnel needs a VPN-specific hint");
    if (api >= 33) {
      tun.route("192.168.1.0", 24, null, RTN_THROW);
      expect(LocalLan.pick(cm, pc).displayNetwork() == wifi, "explicit LAN exclusion");
      tun.route("192.168.1.255", 32, null, RTN_UNICAST);
      blocked(() -> LocalLan.pick(cm, pc), "broadcast captured");
    }
    cm.all = new Network[]{vpn};
    LocalLan.Blocked missing = blocked(() -> LocalLan.pick(cm, pc), "no physical Wi-Fi");
    expect("wifivpn".equals(missing.outcome), "missing physical Wi-Fi has its own hint");
  }

  public static void main(String[] args) throws Exception {
    Peer pc = new Peer(Peer.PREFIX + "|192.168.1.41|" + Peer.encode(new byte[32])
        + "|-|UEM|VXNlcg|020102030405|192.168.1.255|24");
    cases(30, pc);
    cases(35, pc);
    System.out.println("PASS  " + checks + " simulated Android network adapter checks. No packets sent.");
  }
}

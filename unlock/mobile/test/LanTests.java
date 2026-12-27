package cn.yaolink.unlock;

import java.net.InetAddress;
import java.util.Arrays;
import java.util.Collections;
import cn.yaolink.unlock.LanPolicy.Link;
import cn.yaolink.unlock.LanPolicy.Route;
import cn.yaolink.unlock.LanPolicy.Selection;

// Synthetic LinkProperties snapshots only. No DNS, sockets or Android APIs.
public final class LanTests {
  static int checks;

  static void expect(boolean yes, String what) {
    if (!yes) throw new AssertionError(what);
    ++checks;
  }

  static InetAddress ip(String text) throws Exception {
    String[] s = text.split("[.]");
    byte[] a = new byte[4];
    for (int i = 0; i < 4; ++i) a[i] = (byte) Integer.parseInt(s[i]);
    return InetAddress.getByAddress(a);
  }

  static Route route(String subnet, int bits, String iface, String router, boolean unicast)
      throws Exception {
    return new Route(ip(subnet), bits, iface, router == null ? null : ip(router), unicast);
  }

  static Link wifi(long id, String source, int bits, String base, String router) throws Exception {
    Link l = new Link(id, true, false, false, true);
    l.iface = "wlan0";
    l.addAddress(ip(source), bits);
    l.routes.add(route(base, bits, l.iface, null, true));
    if (router != null) l.routes.add(route("0.0.0.0", 0, l.iface, router, true));
    return l;
  }

  static Link standard() throws Exception {
    return wifi(1, "192.168.1.19", 24, "192.168.1.0", "192.168.1.1");
  }

  static Selection select(long active, String peer, String bc, int bits, Link... links)
      throws Exception {
    return LanPolicy.select(Arrays.asList(links), active, ip(peer),
        bc == null ? null : ip(bc), bits).selected;
  }

  static Selection pick(Link... links) throws Exception {
    return select(1, "192.168.1.41", "192.168.1.255", 24, links);
  }

  static Route excluded(String base, int bits) throws Exception {
    return new Route(ip(base), bits, "tun0", null, false, true);
  }

  static Link vpn(long id, String source, int bits, boolean split) throws Exception {
    Link l = new Link(id, true, true, false, true);
    l.iface = "tun0";
    if (source != null) l.addAddress(ip(source), bits);
    l.routes.add(route("0.0.0.0", 0, l.iface, null, true));
    if (split) l.routes.add(excluded("192.168.1.0", 24));
    return l;
  }

  static Selection activeVpn(Link... links) throws Exception {
    return select(11, "192.168.1.41", "192.168.1.255", 24, links);
  }

  static void vpnChecks(Link lan, Selection home) throws Exception {
    Link full = vpn(11, "10.8.0.2", 24, false);
    Selection passive = pick(full, lan);
    expect(home.same(passive) && passive.vpnVisible && !passive.defaultVpn
        && passive.id == lan.id, "passive VPN does not carry traffic");
    expect(home.same(pick(lan, new Link(11, false, true, true, false))),
        "passive VPN need not disclose details");
    expect(activeVpn(lan, full) == null, "default VPN capturing traffic");
    expect(activeVpn(lan) == null, "missing active network");
    expect(activeVpn(lan, new Link(11, true, true, false, true)) == null, "no VPN details");
    Link split = vpn(11, "10.8.0.2", 24, true);
    Selection direct = activeVpn(lan, split);
    expect(direct != null && direct.id == lan.id && direct.defaultId == split.id
        && direct.defaultVpn && direct.vpnVisible && direct.iface.equals(lan.iface)
        && direct.source.equals(lan.source) && direct.router.equals(home.router),
        "explicit VPN exclusion selects physical source and gateway");
    expect(direct.same(activeVpn(split, lan)), "ordering independent");
    expect(!home.same(direct) && !direct.same(passive), "changed active network stops operation");
    expect(!direct.same(select(12, "192.168.1.41", "192.168.1.255", 24,
        lan, vpn(12, "10.8.0.2", 24, true))), "VPN handle changed");
    expect(!direct.same(activeVpn(split, wifi(2, "192.168.1.19", 24,
        "192.168.1.0", "192.168.1.1"))), "physical handle changed under VPN");
    expect(!direct.same(activeVpn(split, wifi(1, "192.168.1.19", 24,
        "192.168.1.0", "192.168.1.2"))), "gateway changed under VPN");
    expect(!direct.same(activeVpn(split, wifi(1, "192.168.1.20", 24,
        "192.168.1.0", "192.168.1.1"))), "source changed under VPN");
    expect(activeVpn(split) == null, "VPN alone is not Wi-Fi");
    expect(activeVpn(split, lan, wifi(2, "192.168.1.21", 24,
        "192.168.1.0", null)) == null, "multiple candidate interfaces under VPN");
    expect(activeVpn(lan, split, new Link(1, true, true, false, true)) == null,
        "duplicate physical handle");
    expect(activeVpn(lan, split, full) == null, "duplicate active handle");
    expect(select(11, "192.168.1.41", "192.168.1.255", 23, lan, split) == null,
        "PC prefix still pinned under VPN");
    for (Link invalid : new Link[]{vpn(11, "192.168.1.8", 32, true),
        vpn(11, "192.168.0.5", 16, true), vpn(11, null, 32, true),
        vpn(11, "0.0.0.0", 32, true), vpn(11, "127.0.0.1", 32, true),
        vpn(11, "10.8.0.2", 0, true)})
      expect(activeVpn(lan, invalid) == null, "overlapping or invalid VPN address");
    for (Link virtual : new Link[]{new Link(11, false, true, false, true),
        new Link(11, true, true, true, true), new Link(11, true, true, false, false)}) {
      virtual.iface = split.iface;
      virtual.addAddress(split.source, split.bits);
      virtual.routes.addAll(split.routes);
      Selection result = activeVpn(lan, virtual);
      expect(virtual.trusted ? direct.same(result) : result == null,
          "virtual radio flags do not override physical selection or trust");
      expect(activeVpn(virtual) == null, "virtual transport never sufficient");
    }
    Link detached = vpn(11, "10.8.0.2", 32, false);
    detached.routes.add(new Route(ip("192.168.1.0"), 24, null, null, false, true));
    expect(direct.same(activeVpn(detached, lan)), "THROW with no egress");
    Link hidden = vpn(11, "10.8.0.2", 32, false);
    hidden.routes.clear();
    expect(activeVpn(lan, hidden) == null, "missing routes do not imply exclusion");
    hidden.routes.add(excluded("0.0.0.0", 0));
    expect(activeVpn(lan, hidden) == null, "default throw alone");
    hidden.routes.clear();
    hidden.routes.add(excluded("192.168.1.41", 32));
    expect(activeVpn(lan, hidden) == null, "only PC excluded");
    hidden.routes.add(excluded("192.168.1.255", 32));
    expect(activeVpn(lan, hidden) != null, "both explicit host exclusions");
    hidden.routes.remove(0);
    expect(activeVpn(lan, hidden) == null, "only broadcast excluded");
    for (Route conflict : new Route[]{
        route("192.168.1.41", 32, "tun0", null, true),
        route("192.168.1.255", 32, "tun0", null, true),
        route("192.168.1.0", 25, "tun0", null, false),
        route("192.168.1.0", 24, "tun0", null, true),
        excluded("192.168.1.0", 24),
        new Route(ip("192.168.1.41"), 32, "tun1", null, false, true),
        new Route(ip("192.168.1.41"), 32, "tun0", ip("10.8.0.1"), false, true)}) {
      Link changed = vpn(11, "10.8.0.2", 32, true);
      changed.routes.add(conflict);
      expect(activeVpn(lan, changed) == null, "VPN route overrides local exclusion");
      Collections.reverse(changed.routes);
      expect(activeVpn(lan, changed) == null, "VPN conflict independent of order");
    }
    Link redirected = standard();
    redirected.routes.add(route("192.168.1.41", 32, "tun0", null, true));
    expect(activeVpn(redirected, split) == null, "physical route points to VPN");
    expect(pick(full, redirected) == null, "passive VPN cannot justify changed Wi-Fi route");
    split.addAddress(ip("10.8.0.3"), 24);
    expect(activeVpn(lan, split) == null, "ambiguous virtual address");
  }

  static void splitChecks(Link lan) throws Exception {
    Link proxy = new Link(11, false, true, false, true);
    proxy.iface = "tun0";
    proxy.addAddress(ip("198.18.0.1"), 30);
    proxy.routes.add(new Route(InetAddress.getByAddress(new byte[16]), 0, "tun0", null, true));
    expect(activeVpn(lan, proxy) == null, "IPv6-only route table");
    proxy.routes.add(route("198.18.0.0", 30, "tun0", null, true));
    expect(activeVpn(lan, proxy) == null, "only TUN auto-route");
    for (Route unknown : new Route[]{
        route("203.0.113.0", 24, "tun1", null, true),
        route("203.0.113.0", 24, "tun0", null, false),
        excluded("203.0.113.0", 24)}) {
      proxy.routes.add(unknown);
      expect(activeVpn(lan, proxy) == null, "no positive split prefix");
      proxy.routes.remove(unknown);
    }
    proxy.routes.add(route("0.0.0.0", 1, "tun0", null, true));
    proxy.routes.add(route("128.0.0.0", 2, "tun0", null, true));
    proxy.routes.add(route("224.0.0.0", 3, "tun0", null, true));
    Selection selected = activeVpn(proxy, lan);
    expect(selected != null && selected.id == lan.id && selected.defaultVpn
        && selected.source.equals(lan.source), "split route gap for both addresses");
    expect(selected.same(activeVpn(lan, proxy)), "independent of adapter order");
    expect(activeVpn(proxy) == null, "no physical Wi-Fi on split VPN");
    expect(activeVpn(proxy, wifi(1, "192.168.1.19", 23, "192.168.0.0", null)) == null,
        "split VPN never waives prefix check");
    expect(activeVpn(lan, proxy, wifi(4, "192.168.1.24", 24, "192.168.1.0", null)) == null,
        "split VPN never waives Wi-Fi uniqueness");
    for (Route capture : new Route[]{
        route("128.0.0.0", 1, "tun0", null, true),
        route("192.168.1.41", 32, "tun0", null, true),
        route("192.168.1.255", 32, "tun0", null, true),
        route("192.168.1.128", 25, "tun0", null, false),
        excluded("192.168.1.41", 32),
        excluded("192.168.1.255", 32),
        route("0.0.0.0", 0, "tun0", null, true),
        route("203.0.113.0", 33, "tun0", null, true)}) {
      proxy.routes.add(capture);
      expect(activeVpn(lan, proxy) == null, "capture, incomplete exclusion or malformed route");
      Collections.reverse(proxy.routes);
      expect(activeVpn(proxy, lan) == null, "route order never opens denied split");
      proxy.routes.remove(capture);
    }
  }

  public static void main(String[] args) throws Exception {
    Link lan = standard();
    Selection home = pick(lan);
    expect(home != null && home.subnet.equals("192.168.1.0/24")
        && home.router.equals("192.168.1.1") && home.source.equals(ip("192.168.1.19")), "home");
    expect(home.same(pick(standard())), "unchanged route");
    expect(!home.same(null), "link lost");
    Link cell = new Link(10, false, false, true, true);
    expect(home.same(pick(lan, cell)), "inactive cellular");
    expect(select(10, "192.168.1.41", "192.168.1.255", 24, lan, cell) == null, "cellular default");
    vpnChecks(lan, home);
    splitChecks(lan);
    expect(pick(lan, wifi(2, "192.168.1.50", 24, "192.168.1.0", null)) == null, "ambiguous Wi-Fi");
    expect(pick() == null, "empty");
    for (Link wrong : new Link[]{new Link(1, false, false, false, true),
        new Link(1, true, false, true, true), new Link(1, true, true, false, true),
        new Link(1, true, false, false, false)}) {
      wrong.iface = lan.iface;
      wrong.addAddress(lan.source, lan.bits);
      wrong.routes.addAll(lan.routes);
      expect(pick(wrong) == null, "non-Wi-Fi, cellular, VPN or untrusted link");
    }
    expect(pick(wifi(1, "192.168.1.19", 24, "192.168.1.0", null)).router.equals(""), "isolated LAN");
    expect(!home.same(pick(wifi(1, "192.168.1.20", 24, "192.168.1.0", "192.168.1.1"))), "DHCP changed");
    expect(!home.same(pick(wifi(1, "192.168.1.19", 24, "192.168.1.0", "192.168.1.2"))), "gateway changed");
    expect(!home.same(select(2, "192.168.1.41", "192.168.1.255", 24,
        wifi(2, "192.168.1.19", 24, "192.168.1.0", "192.168.1.1"))), "new network handle");
    expect(pick(wifi(1, "192.168.1.19", 24, "192.168.1.0", "192.168.2.1")) == null, "gateway off link");
    expect(pick(wifi(1, "192.168.1.19", 24, "192.168.1.0", "192.168.1.41")) == null, "target equals router");
    expect(pick(wifi(1, "192.168.1.19", 23, "192.168.0.0", "192.168.1.1")) == null,
        "same directed broadcast with different PC mask");
    for (String pc : new String[]{"192.168.1.0", "192.168.1.19", "192.168.1.255",
        "192.168.2.41", "8.8.8.8", "127.0.0.1"})
      expect(select(1, pc, "192.168.1.255", 24, lan) == null, "invalid peer " + pc);
    for (String bc : new String[]{null, "255.255.255.255", "192.168.1.42",
        "192.168.1.127", "192.168.3.255"})
      expect(select(1, "192.168.1.41", bc, 24, lan) == null, "invalid broadcast " + bc);
    for (Route conflict : new Route[]{
        route("192.168.1.41", 32, "wlan0", "192.168.1.1", true),
        route("192.168.1.255", 32, "wlan0", "192.168.1.1", true),
        route("192.168.1.0", 25, "tun0", null, true),
        route("192.168.1.0", 24, "wlan0", "192.168.1.1", true),
        route("192.168.1.41", 32, "wlan0", null, false),
        route("0.0.0.0", 0, "wlan0", "192.168.1.2", true)}) {
      Link changed = standard();
      changed.routes.add(conflict);
      expect(pick(changed) == null, "route conflict");
      Collections.reverse(changed.routes);
      expect(pick(changed) == null, "conflict independent of order");
    }
    Link missing = standard();
    missing.routes.remove(0);
    expect(pick(missing) == null, "only a default route");
    Link changed = standard();
    changed.addAddress(InetAddress.getByAddress(new byte[16]), 64);
    expect(home.same(pick(changed)), "ignore IPv6");
    changed.addAddress(ip("192.168.1.5"), 24);
    expect(pick(changed) == null, "two IPv4 source addresses");
    expect(select(1, "10.20.3.4", "10.20.3.255", 23,
        wifi(1, "10.20.2.5", 23, "10.20.2.0", "10.20.2.1")) != null, "valid /23");
    expect(select(1, "172.16.0.5", "172.16.0.7", 30,
        wifi(1, "172.16.0.6", 30, "172.16.0.4", null)) != null, "valid private /30");
    expect(select(1, "172.16.0.5", "172.16.0.5", 31,
        wifi(1, "172.16.0.4", 31, "172.16.0.4", null)) == null, "point to point");

    byte[] mac = {2, 1, 2, 3, 4, 5};
    byte[] packet = new byte[102];
    Arrays.fill(packet, 0, 6, (byte) 255);
    for (int offset = 6; offset < 102; offset += 6) System.arraycopy(mac, 0, packet, offset, 6);
    expect(LanPolicy.validPacket(mac, packet), "magic packet");
    packet[101] ^= 1;
    expect(!LanPolicy.validPacket(mac, packet), "wrong packet");
    expect(!LanPolicy.validPacket(mac, new byte[103]), "extra payload");
    expect(!LanPolicy.validMac(new byte[6]) && !LanPolicy.validMac(new byte[]{1,2,3,4,5,6})
        && !LanPolicy.validMac(null), "invalid MAC");
    System.out.println("PASS  " + checks + " synthetic LAN and WOL checks. No network traffic.");
  }
}

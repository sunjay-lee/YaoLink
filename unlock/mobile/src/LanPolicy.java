package cn.yaolink.unlock;

import java.net.Inet4Address;
import java.net.InetAddress;
import java.nio.ByteBuffer;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;

// Pure IPv4 selection rules. No DNS, socket creation or platform calls.
final class LanPolicy {
  private LanPolicy() {}

  static final class Route {
    final InetAddress destination, gateway;
    final int bits;
    final String iface;
    final boolean unicast, excluded;
    Route(InetAddress destination, int bits, String iface, InetAddress gateway, boolean unicast) {
      this(destination, bits, iface, gateway, unicast, false);
    }
    Route(InetAddress destination, int bits, String iface, InetAddress gateway,
        boolean unicast, boolean excluded) {
      this.destination = destination;
      this.bits = bits;
      this.iface = iface;
      this.gateway = gateway;
      this.unicast = unicast;
      this.excluded = excluded;
    }
  }

  static final class Link {
    final long id;
    final boolean wifi, vpn, cellular, trusted;
    String iface;
    InetAddress source;
    int bits, addresses;
    final List<Route> routes = new ArrayList<>();
    Link(long id, boolean wifi, boolean vpn, boolean cellular, boolean trusted) {
      this.id = id;
      this.wifi = wifi;
      this.vpn = vpn;
      this.cellular = cellular;
      this.trusted = trusted;
    }
    void addAddress(InetAddress address, int length) {
      if (address instanceof Inet4Address) {
        source = address;
        bits = length;
        addresses++;
      }
    }
  }

  static final class Selection {
    final long id, defaultId;
    final boolean vpnVisible, defaultVpn;
    final String iface, subnet, router;
    final int bits;
    final InetAddress source, peer, broadcast;
    Selection(Link link, InetAddress peer, InetAddress broadcast, String router,
        Link active, boolean visibleVpn) {
      id = link.id;
      defaultId = active.id;
      defaultVpn = active.vpn;
      vpnVisible = visibleVpn;
      iface = link.iface;
      source = link.source;
      bits = link.bits;
      this.peer = peer;
      this.broadcast = broadcast;
      this.router = router;
      int base = number(source) & mask(bits);
      subnet = (base >>> 24) + "." + ((base >>> 16) & 255) + "."
          + ((base >>> 8) & 255) + "." + (base & 255) + "/" + bits;
    }
    boolean same(Selection next) {
      return next != null && id == next.id && defaultId == next.defaultId
          && defaultVpn == next.defaultVpn && iface.equals(next.iface) && bits == next.bits
          && source.equals(next.source) && peer.equals(next.peer)
          && broadcast.equals(next.broadcast) && router.equals(next.router);
    }
  }

  private static boolean private4(InetAddress ip) {
    return ip instanceof Inet4Address && ip.isSiteLocalAddress();
  }

  private static int number(InetAddress address) {
    return ByteBuffer.wrap(address.getAddress()).getInt();
  }

  private static int mask(int bits) { return bits == 0 ? 0 : -1 << (32 - bits); }

  // Only an unambiguous longest-prefix decision counts. For Wi-Fi require
  // the connected subnet route as well. An explicit VPN exclusion (THROW)
  // may have no egress interface. Never relax the physical interface check.
  private static boolean routedLocally(Link link, int target) {
    int longest = -1;
    boolean subnetRoute = false, accepted = false;
    for (Route r : link.routes) {
      if (!(r.destination instanceof Inet4Address)) continue;
      if (r.bits < 0 || r.bits > 32) return false;
      if (((target ^ number(r.destination)) & mask(r.bits)) != 0) continue;
      boolean matching = r.gateway == null && link.iface.equals(r.iface);
      boolean onLink = matching && r.unicast && !r.excluded;
      boolean excluded = r.gateway == null && (r.iface == null || link.iface.equals(r.iface))
          && r.excluded && !r.unicast && r.bits > 0;
      if (r.bits == link.bits && onLink) subnetRoute = true;
      if (r.bits > longest) {
        longest = r.bits;
        accepted = link.vpn ? excluded : onLink;
      } else if (r.bits == longest) {
        accepted = false;
      }
    }
    return (link.vpn || subnetRoute) && accepted;
  }

  // Split VPNs can instead install just the IPv4 prefixes they handle.
  // Neither endpoint may match ANY entry in this case (including rejects).
  // A missing table or the tunnel's own connected route is not evidence.
  private static boolean splitPrefixes(Link vpn, int target, int broadcast) {
    boolean positive = false;
    for (Route r : vpn.routes) {
      if (!(r.destination instanceof Inet4Address)) continue;
      if (r.bits < 1 || r.bits > 32) return false;
      int prefix = mask(r.bits), base = number(r.destination) & prefix;
      if ((target & prefix) == base || (broadcast & prefix) == base) return false;
      if (r.unicast && !r.excluded && vpn.iface.equals(r.iface)
          && (r.bits < vpn.bits || (number(vpn.source) & prefix) != base)) positive = true;
    }
    return positive;
  }

  private static boolean outsideVpn(Link vpn, Link physical, int target, int broadcast) {
    // A VPN may report no underlying transport or multiple radios. Its
    // labels do not describe the independently checked physical socket.
    if (!vpn.trusted || vpn.id == physical.id
        || vpn.iface == null || vpn.iface.isEmpty() || vpn.iface.equals(physical.iface)
        || vpn.addresses != 1 || vpn.bits < 1 || vpn.bits > 32
        || vpn.source.isAnyLocalAddress() || vpn.source.isLoopbackAddress()
        || vpn.source.isMulticastAddress()) return false;
    int shared = mask(Math.min(vpn.bits, physical.bits));
    if (((number(vpn.source) ^ number(physical.source)) & shared) == 0) return false;
    return (routedLocally(vpn, target) && routedLocally(vpn, broadcast))
        || splitPrefixes(vpn, target, broadcast);
  }

  private static Selection choose(Link link, InetAddress pc, InetAddress broadcast,
      Link active, boolean visibleVpn) {
    if (link.id == 0 || !link.wifi || link.vpn || link.cellular || !link.trusted
        || link.iface == null || link.iface.isEmpty() || link.addresses != 1
        || !private4(link.source) || link.bits < 8 || link.bits > 30) return null;
    int local = number(link.source), remote = number(pc);
    int netmask = mask(link.bits), base = local & netmask, dest = base | ~netmask;
    if (dest != number(broadcast)) return null;
    if ((local >>> 24 == 172 && link.bits < 12) || (local >>> 24 == 192 && link.bits < 16))
      return null;
    if (remote == local || (remote & netmask) != base
        || local == base || local == dest || remote == base || remote == dest
        || !routedLocally(link, remote) || !routedLocally(link, dest)) return null;
    String router = "";
    for (Route r : link.routes) {
      if (!(r.destination instanceof Inet4Address) || r.bits != 0) continue;
      if (!router.isEmpty() || !link.iface.equals(r.iface) || !r.unicast || r.excluded
          || !private4(r.gateway)) return null;
      int gateway = number(r.gateway);
      if ((gateway & netmask) != base || gateway == base || gateway == dest
          || gateway == local || gateway == remote) return null;
      router = r.gateway.getHostAddress();
    }
    return new Selection(link, pc, broadcast, router, active, visibleVpn);
  }

  static final class Decision {
    static final Decision NO_LAN = new Decision(null, false);
    static final Decision VPN_BLOCKED = new Decision(null, true);
    final Selection selected;
    final boolean vpnBlocked;
    private Decision(Selection selected, boolean vpnBlocked) {
      this.selected = selected;
      this.vpnBlocked = vpnBlocked;
    }
  }

  static Decision select(List<Link> links, long active, InetAddress pc, InetAddress broadcast, int pcBits) {
    if (active == 0 || !private4(pc) || !private4(broadcast)) return Decision.NO_LAN;
    Link current = null;
    boolean visibleVpn = false;
    HashSet<Long> ids = new HashSet<>();
    for (Link link : links) {
      if (link.id == 0 || !ids.add(link.id)) return Decision.NO_LAN;
      if (link.vpn) visibleVpn = true;
      if (link.id == active) current = link;
    }
    if (current == null) return Decision.NO_LAN;
    Selection selected = null;
    Link physical = null;
    for (Link link : links) {
      Selection candidate = choose(link, pc, broadcast, current, visibleVpn);
      if (candidate == null) continue;
      if (selected != null || candidate.bits != pcBits) return Decision.NO_LAN;
      if (!current.vpn && candidate.id != active) return Decision.NO_LAN;
      physical = link;
      selected = candidate;
    }
    if (selected == null) return Decision.NO_LAN;
    if (current.vpn && !outsideVpn(current, physical, number(pc), number(broadcast)))
      return Decision.VPN_BLOCKED;
    return new Decision(selected, false);
  }

  static boolean validMac(byte[] mac) {
    if (mac == null || mac.length != 6 || (mac[0] & 1) != 0) return false;
    int nonzero = 0;
    for (byte v : mac) nonzero |= v;
    return nonzero != 0;
  }

  static boolean validPacket(byte[] mac, byte[] packet) {
    if (!validMac(mac) || packet == null || packet.length != 102) return false;
    for (int i = 0; i < packet.length; ++i)
      if (packet[i] != (i < 6 ? (byte) 255 : mac[i % 6])) return false;
    return true;
  }
}

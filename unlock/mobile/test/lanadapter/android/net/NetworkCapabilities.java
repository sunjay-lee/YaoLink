package android.net;

public final class NetworkCapabilities {
  public static final int TRANSPORT_CELLULAR = 0, TRANSPORT_WIFI = 1, TRANSPORT_BLUETOOTH = 2,
      TRANSPORT_ETHERNET = 3, TRANSPORT_VPN = 4, TRANSPORT_WIFI_AWARE = 5, TRANSPORT_LOWPAN = 6,
      TRANSPORT_USB = 8, TRANSPORT_THREAD = 9, TRANSPORT_SATELLITE = 10;
  public static final int NET_CAPABILITY_WIFI_P2P = 6, NET_CAPABILITY_NOT_RESTRICTED = 13,
      NET_CAPABILITY_TRUSTED = 14, NET_CAPABILITY_NOT_VPN = 15, NET_CAPABILITY_CAPTIVE_PORTAL = 17;

  private final int[] transports;
  NetworkCapabilities(int[] transports) { this.transports = transports; }
  public boolean hasTransport(int t) {
    for (int v : transports) if (v == t) return true;
    return false;
  }
  public boolean hasCapability(int c) {
    return c == NET_CAPABILITY_NOT_RESTRICTED || c == NET_CAPABILITY_TRUSTED
        || (c == NET_CAPABILITY_NOT_VPN && !hasTransport(TRANSPORT_VPN));
  }
}

package android.net;
public final class ConnectivityManager {
  public Network active;
  public Network[] all;
  public Network getActiveNetwork() { return active; }
  public Network[] getAllNetworks() { return all; }
  public NetworkCapabilities getNetworkCapabilities(Network n) { return n.caps; }
  public LinkProperties getLinkProperties(Network n) { return n.lp; }
}

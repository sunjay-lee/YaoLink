package android.net;

import java.net.*;

public final class Network {
  public final LinkProperties lp;
  public final NetworkCapabilities caps;
  public boolean denied;
  public Socket tcp;
  public DatagramSocket udp;
  private final long id;

  public Network(long id, LinkProperties lp, int... transports) {
    this.id = id;
    this.lp = lp;
    caps = new NetworkCapabilities(transports);
  }

  public long getNetworkHandle() { return id; }
  public void bindSocket(Socket s) throws SocketException {
    if (s.isBound() || s.isConnected()) throw new AssertionError("late TCP bind");
    if (denied) throw new SocketException("network denied");
    tcp = s;
  }
  public void bindSocket(DatagramSocket s) throws SocketException {
    if (s.isBound() || s.isConnected()) throw new AssertionError("late UDP bind");
    if (denied) throw new SecurityException("network denied");
    udp = s;
  }
}

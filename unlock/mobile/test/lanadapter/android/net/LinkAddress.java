package android.net;

import java.net.InetAddress;

public final class LinkAddress {
  private final InetAddress address;
  private final int bits;

  public LinkAddress(String literal, int bits) throws Exception {
    String[] parts = literal.split("[.]");
    byte[] bytes = new byte[4];
    for (int i = 0; i < 4; ++i) bytes[i] = (byte) Integer.parseInt(parts[i]);
    address = InetAddress.getByAddress(bytes);
    this.bits = bits;
  }
  public InetAddress getAddress() { return address; }
  public int getPrefixLength() { return bits; }
}

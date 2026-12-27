package cn.yaolink.unlock;

import java.net.InetAddress;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.Base64;

final class Peer {
  static final String PREFIX = "yaolink-unlock3";
  final InetAddress ip;
  final String pin, host, username, metadata;
  final InetAddress broadcast;
  final byte[] mac;
  final int prefix;

  static String encode(byte[] raw) {
    return Base64.getUrlEncoder().withoutPadding().encodeToString(raw);
  }

  static byte[] decode(String value) {
    byte[] raw = Base64.getUrlDecoder().decode(value);
    if (!encode(raw).equals(value)) throw new IllegalArgumentException();
    return raw;
  }

  static void check(boolean valid) {
    if (!valid) throw new IllegalArgumentException();
  }

  static String label(String value) throws Exception {
    String text = StandardCharsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(decode(value))).toString();
    check(!text.trim().isEmpty() && text.length() <= 256);
    for (int i = 0; i < text.length(); ++i)
      check(!Character.isISOControl(text.charAt(i))
          && Character.getType(text.charAt(i)) != Character.FORMAT
          && text.charAt(i) != '\u2028' && text.charAt(i) != '\u2029');
    return text;
  }

  // Parse numeric IPv4 locally without resolving user-provided host names.
  static InetAddress address(String value) throws Exception {
    String[] parts = value.split("[.]", -1);
    check(parts.length == 4);
    byte[] octets = new byte[4];
    for (int i = 0; i < 4; ++i) {
      check(parts[i].matches("0|[1-9][0-9]{0,2}"));
      int n = Integer.parseInt(parts[i]);
      check(n < 256);
      octets[i] = (byte) n;
    }
    InetAddress addr = InetAddress.getByAddress(octets);
    check(addr.isSiteLocalAddress());
    return addr;
  }

  Peer(String metadata) throws Exception {
    check(metadata != null && metadata.length() < 1024);
    String[] f = metadata.split("[|]", -1);
    check(f.length == 9 && f[0].equals(PREFIX) && f[3].equals("-"));
    this.metadata = metadata;
    ip = address(f[1]);
    check(decode(f[2]).length == 32);
    pin = f[2];
    host = label(f[4]);
    username = label(f[5]);
    check(f[8].matches("[1-9][0-9]?"));
    prefix = Integer.parseInt(f[8]);
    check(prefix >= 8 && prefix <= 30);
    check(f[6].matches("[a-fA-F0-9]{12}"));
    mac = new byte[6];
    for (int i = 0; i < 6; ++i)
      mac[i] = (byte) Integer.parseInt(f[6].substring(i * 2, i * 2 + 2), 16);
    check((mac[0] & 1) == 0 && !Arrays.equals(mac, new byte[6]));
    broadcast = address(f[7]);
    int dest = ByteBuffer.wrap(broadcast.getAddress()).getInt();
    int origin = ByteBuffer.wrap(ip.getAddress()).getInt();
    int mask = -1 << (32 - prefix);
    check(dest == (origin | ~mask) && dest != origin && origin != (origin & mask));
  }

  String shortPin() { return pin.substring(0, 12); }

  static Peer parse(String qr, byte[] pair) throws Exception {
    check(qr != null && qr.length() <= 1024 && pair.length == 32);
    String[] fields = qr.split("[|]", -1);
    check(fields.length == 9);
    byte[] secret = decode(fields[3]);
    try {
      check(secret.length == 32);
      fields[3] = "-";
      Peer result = new Peer(String.join("|", fields));
      System.arraycopy(secret, 0, pair, 0, 32);
      return result;
    } finally {
      Arrays.fill(secret, (byte) 0);
    }
  }

  byte[] wakePacket() {
    check(mac != null && broadcast != null);
    byte[] packet = new byte[102];
    Arrays.fill(packet, 0, 6, (byte) 255);
    for (int i = 6; i < packet.length; i += 6) System.arraycopy(mac, 0, packet, i, 6);
    return packet;
  }
}

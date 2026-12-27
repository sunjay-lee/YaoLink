package cn.yaolink.unlock;

import java.io.*;
import java.math.BigInteger;
import java.net.InetAddress;
import java.nio.charset.StandardCharsets;
import java.security.*;
import java.security.interfaces.ECPublicKey;
import java.security.interfaces.RSAPublicKey;
import java.security.spec.MGF1ParameterSpec;
import java.security.spec.RSAKeyGenParameterSpec;
import javax.crypto.Cipher;
import javax.crypto.spec.OAEPParameterSpec;
import javax.crypto.spec.PSource;
import java.security.spec.ECGenParameterSpec;
import java.util.Arrays;
import javax.crypto.SecretKey;
import javax.crypto.spec.SecretKeySpec;

// Local mock only. Fresh software P-256 and RSA keys stand in for the Android
// Keystore keys. No biometric claim or actual Windows login is made here.
public final class ProtocolClient {
  static InetAddress local;

  static void expect(int got, int wanted) {
    if (got != wanted) throw new AssertionError("Unexpected protocol status " + got);
  }

  static void reject(String value) throws Exception {
    try { Peer.address(value); throw new AssertionError("Invalid address accepted"); }
    catch (IllegalArgumentException expected) {}
  }

  static void field(BigInteger value, byte[] out, int offset, int size) {
    byte[] b = value.toByteArray();
    if (value.signum() < 0 || value.bitLength() > size * 8) throw new AssertionError("Oversize field");
    int count = Math.min(size, b.length);
    System.arraycopy(b, b.length - count, out, offset + size - count, count);
  }

  static int authorize(Peer pc, int op, SecretKey key, PrivateKey signer, PrivateKey unwrapKey)
      throws Exception {
    try (Wire wire = new Wire(pc)) {
      expect(wire.beginAt(local, op, key), 1);
      Cipher decrypt = Cipher.getInstance("RSA/ECB/OAEPWithSHA-256AndMGF1Padding");
      decrypt.init(Cipher.DECRYPT_MODE, unwrapKey,
          new OAEPParameterSpec("SHA-256", "MGF1", MGF1ParameterSpec.SHA1, PSource.PSpecified.DEFAULT));
      byte[] share = wire.unwrap(decrypt);
      try {
        expect(share.length, 32);
        Signature sign = Signature.getInstance("SHA256withECDSA");
        sign.initSign(signer);
        sign.update(wire.signingInput());
        sign.update(share);
        return wire.finish(sign.sign(), share);
      } finally {
        Arrays.fill(share, (byte) 0);
      }
    }
  }

  public static void main(String[] args) throws Exception {
    local = InetAddress.getByAddress(new byte[]{127, 0, 0, 1});
    reject("127.0.0.1");
    reject("192.168.00.8");
    reject("10.2.3.256");
    reject("8.8.8.8");
    reject("host.example");
    String qr = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8)).readLine();
    if (qr == null) throw new EOFException("Missing loopback QR");
    byte[] pair = new byte[32], issued = new byte[32];
    KeyPairGenerator gen = KeyPairGenerator.getInstance("EC");
    gen.initialize(new ECGenParameterSpec("secp256r1"));
    KeyPair device = gen.generateKeyPair();
    ECPublicKey pk = (ECPublicKey) device.getPublic();
    KeyPairGenerator rsa = KeyPairGenerator.getInstance("RSA");
    rsa.initialize(new RSAKeyGenParameterSpec(2048, RSAKeyGenParameterSpec.F4));
    KeyPair unwrap = rsa.generateKeyPair();
    RSAPublicKey wrapping = (RSAPublicKey) unwrap.getPublic();
    expect(wrapping.getPublicExponent().intValueExact(), 65537);
    byte[] point = new byte[321];
    point[0] = 4;
    field(pk.getW().getAffineX(), point, 1, 32);
    field(pk.getW().getAffineY(), point, 33, 32);
    field(wrapping.getModulus(), point, 65, 256);
    try {
      Peer p = Peer.parse(qr, pair);
      if (p.metadata.contains(Peer.encode(pair))) throw new AssertionError("Pair code retained");
      if (p.mac != null) {
        byte[] packet = p.wakePacket();
        expect(packet.length, 102);
        for (int i = 0; i < 102; ++i) expect(packet[i], i < 6 ? (byte) 255 : p.mac[i % 6]);
      }
      expect(new Wire(p).pairAt(local, pair, point, issued), 0);
      if (Arrays.equals(issued, new byte[32])) throw new AssertionError("Missing status key");
      SecretKey key = new SecretKeySpec(issued, "HmacSHA256");
      Arrays.fill(issued, (byte) 0);
      expect(authorize(p, Wire.CHECK, key, device.getPrivate(), unwrap.getPrivate()), 2);
      expect(new Wire(p).statusAt(local, key), 1);
      expect(authorize(p, Wire.UNLOCK, key, device.getPrivate(), unwrap.getPrivate()), 0);
      System.out.println("PASS  Android/JVM TLS 1.3, P-256/RSA pair, OAEP + signed rehearsal, readiness and signed unlock.");
    } finally {
      Arrays.fill(pair, (byte) 0);
      Arrays.fill(issued, (byte) 0);
    }
  }
}

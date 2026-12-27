package cn.yaolink.unlock;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.security.*;
import java.util.*;
import java.util.concurrent.*;
import java.security.interfaces.ECPublicKey;
import java.security.interfaces.RSAPublicKey;
import java.security.spec.MGF1ParameterSpec;
import java.security.spec.RSAKeyGenParameterSpec;
import javax.crypto.Cipher;
import javax.crypto.spec.OAEPParameterSpec;
import javax.crypto.spec.PSource;
import javax.crypto.Mac;
import javax.crypto.SecretKey;
import javax.crypto.spec.SecretKeySpec;
import javax.net.ssl.*;

// Local ephemeral TLS fixture and synthetic keys only. Each peer checks
// precisely what arrived on its one loopback connection.
public final class GuardTests {
  static InetAddress local;
  static SSLServerSocket server;
  static final byte[] DOMAIN = "YaoLinkUnlock-v3".getBytes(StandardCharsets.US_ASCII);
  static final OAEPParameterSpec OAEP =
      new OAEPParameterSpec("SHA-256", "MGF1", MGF1ParameterSpec.SHA1, PSource.PSpecified.DEFAULT);
  static KeyPair wrapping, signing;
  static final SecureRandom random = new SecureRandom();
  static final SecretKey key = new SecretKeySpec(randomBytes(32), "HmacSHA256");

  static byte[] randomBytes(int n) {
    byte[] bytes = new byte[n];
    random.nextBytes(bytes);
    return bytes;
  }

  static void check(boolean ok) { if (!ok) throw new AssertionError(); }

  interface Checked { void run() throws Exception; }
  interface Handler { void serve(SSLSocket s) throws Exception; }

  static void rejects(Class<? extends Exception> type, Checked test) throws Exception {
    try {
      test.run();
      throw new AssertionError("Expected " + type.getSimpleName());
    } catch (Exception error) {
      if (!type.isInstance(error)) throw error;
    }
  }

  static void noSigning(Wire wire) throws Exception {
    check(wire.biometricMillis() == 0);
    rejects(IllegalStateException.class, wire::signingInput);
    rejects(IllegalStateException.class, () -> wire.finish(new byte[70], new byte[32]));
  }

  static void exchange(Handler handler, Checked client) throws Exception {
    FutureTask<Void> task = new FutureTask<>(() -> {
      try (SSLSocket s = (SSLSocket) server.accept()) {
        s.setSoTimeout(3000);
        handler.serve(s);
      }
      return null;
    });
    Thread thread = new Thread(task, "loopback fixture");
    thread.setDaemon(true);
    thread.start();
    client.run();
    task.get(5, TimeUnit.SECONDS);
  }

  static DataInputStream request(SSLSocket s, int op, SecretKey k, byte[] pub) throws Exception {
    s.startHandshake();
    check("TLSv1.3".equals(s.getSession().getProtocol()));
    byte[] challenge = randomBytes(32);
    s.getOutputStream().write(challenge);
    DataInputStream in = new DataInputStream(s.getInputStream());
    check(in.readUnsignedByte() == op);
    byte[] tag = new byte[32];
    in.readFully(tag);
    Mac hmac = Mac.getInstance("HmacSHA256");
    hmac.init(k);
    hmac.update(challenge);
    hmac.update((byte) op);
    if (pub != null) {
      byte[] point = new byte[321];
      in.readFully(point);
      check(Arrays.equals(point, pub));
      hmac.update(point);
    }
    check(MessageDigest.isEqual(tag, hmac.doFinal()));
    return in;
  }

  static void trustFailure(Peer pc) throws Exception {
    exchange(s -> {
      try {
        s.startHandshake();
        check(s.getInputStream().read() == -1);
      } catch (SSLException | SocketException expected) {}
    }, () -> {
      try (Wire w = new Wire(pc)) {
        rejects(SSLException.class, () -> w.statusAt(local, key));
        noSigning(w);
      }
    });
  }

  static void nonSigning(Peer pc, int op, int reply) throws Exception {
    exchange(s -> {
      DataInputStream in = request(s, op, key, null);
      s.getOutputStream().write(reply);
      check(in.read() == -1); // Not even a signature length.
    }, () -> {
      try (Wire w = new Wire(pc)) {
        int actual = op == Wire.STATUS ? w.statusAt(local, key) : w.beginAt(local, op, key);
        check(actual == reply);
        noSigning(w);
        rejects(IllegalStateException.class, () -> w.beginAt(local, Wire.CHECK, key));
      }
    });
  }

  static void field(byte[] out, int offset, int width, java.math.BigInteger value) {
    check(value.signum() >= 0 && value.bitLength() <= width * 8);
    byte[] raw = value.toByteArray();
    int n = Math.min(raw.length, width);
    System.arraycopy(raw, raw.length - n, out, offset + width - n, n);
  }

  static byte[] publicKeys() {
    byte[] pub = new byte[321];
    pub[0] = 4;
    ECPublicKey ec = (ECPublicKey) signing.getPublic();
    field(pub, 1, 32, ec.getW().getAffineX());
    field(pub, 33, 32, ec.getW().getAffineY());
    field(pub, 65, 256, ((RSAPublicKey) wrapping.getPublic()).getModulus());
    return pub;
  }

  static Cipher decryptor() throws Exception {
    Cipher c = Cipher.getInstance("RSA/ECB/OAEPWithSHA-256AndMGF1Padding");
    c.init(Cipher.DECRYPT_MODE, wrapping.getPrivate(), OAEP);
    return c;
  }

  static byte[] wrap(int op, byte[] share) throws Exception {
    byte[] data = Arrays.copyOf(DOMAIN, DOMAIN.length + 1 + share.length);
    data[DOMAIN.length] = (byte) op;
    System.arraycopy(share, 0, data, DOMAIN.length + 1, share.length);
    Cipher c = Cipher.getInstance("RSA/ECB/OAEPWithSHA-256AndMGF1Padding");
    c.init(Cipher.ENCRYPT_MODE, wrapping.getPublic(), OAEP);
    try { return c.doFinal(data); }
    finally { Arrays.fill(data, (byte) 0); }
  }

  static DataInputStream challenge(SSLSocket socket, int op, byte[] nonce, byte[] wrapped)
      throws Exception {
    DataInputStream in = request(socket, op, key, null);
    OutputStream out = socket.getOutputStream();
    out.write(1);
    out.write(nonce);
    out.write(wrapped);
    out.flush();
    return in;
  }

  static void bounds(Peer pc, int signatureSize, int shareSize) throws Exception {
    byte[] wrapped = wrap(Wire.CHECK, randomBytes(32));
    exchange(s -> {
      DataInputStream in = challenge(s, Wire.CHECK, randomBytes(32), wrapped);
      check(in.read() == -1);
    }, () -> {
      try (Wire w = new Wire(pc)) {
        check(w.beginAt(local, Wire.CHECK, key) == 1);
        if (signatureSize < 0) w.close();
        else {
          byte[] raw = w.unwrap(decryptor());
          try {
            rejects(IllegalArgumentException.class, () ->
                w.finish(new byte[signatureSize], Arrays.copyOf(raw, shareSize)));
          } finally { Arrays.fill(raw, (byte) 0); }
        }
        noSigning(w);
      }
    });
  }

  static void truncated(Peer pc, int n) throws Exception {
    exchange(s -> {
      request(s, Wire.UNLOCK, key, null);
      s.getOutputStream().write(1);
      s.getOutputStream().write(randomBytes(n));
    }, () -> {
      try (Wire w = new Wire(pc)) {
        rejects(EOFException.class, () -> w.beginAt(local, Wire.UNLOCK, key));
        noSigning(w);
      }
    });
  }

  static void partialPair(Peer pc) throws Exception {
    byte[] secret = randomBytes(32), pub = publicKeys(), issued = randomBytes(32);
    exchange(s -> {
      request(s, Wire.PAIR, new SecretKeySpec(secret, "HmacSHA256"), pub);
      s.getOutputStream().write(0);
      s.getOutputStream().write(randomBytes(31));
    }, () -> {
      try (Wire w = new Wire(pc)) {
        rejects(EOFException.class, () -> w.pairAt(local, secret, pub, issued));
        check(Arrays.equals(issued, new byte[32]));
        noSigning(w);
      } finally { Arrays.fill(secret, (byte) 0); }
    });
  }

  static byte[] message(int op, byte[] nonce, byte[] wrapped) throws Exception {
    ByteArrayOutputStream out = new ByteArrayOutputStream();
    out.write(DOMAIN);
    out.write(op);
    out.write(nonce);
    out.write(wrapped);
    return out.toByteArray();
  }

  static boolean verify(byte[] message, byte[] share, byte[] proof) throws Exception {
    Signature verifier = Signature.getInstance("SHA256withECDSA");
    verifier.initVerify(signing.getPublic());
    verifier.update(message);
    verifier.update(share);
    return verifier.verify(proof);
  }

  static void wrongEnvelope(Peer pc, int encodedOp, int n) throws Exception {
    byte[] wrapped = wrap(encodedOp, randomBytes(n));
    exchange(s -> {
      DataInputStream in = challenge(s, Wire.UNLOCK, randomBytes(32), wrapped);
      check(in.read() == -1);
    }, () -> {
      try (Wire w = new Wire(pc)) {
        check(w.beginAt(local, Wire.UNLOCK, key) == 1);
        Cipher cipher = decryptor();
        rejects(Exception.class, () -> w.unwrap(cipher));
      }
    });
  }

  static void oneShot(Peer pc, int op) throws Exception {
    byte[] nonce = randomBytes(32), sample = randomBytes(32);
    byte[] wrapped = wrap(op, sample);
    check(wrapped.length == 256);
    try {
      exchange(s -> {
        DataInputStream in = challenge(s, op, nonce, wrapped);
        int length = in.readUnsignedByte();
        check(length >= 8 && length <= 72);
        byte[] signature = new byte[length];
        in.readFully(signature);
        byte[] share = new byte[32];
        try {
          in.readFully(share);
          check(Arrays.equals(sample, share));
          check(verify(message(op, nonce, wrapped), share, signature));
          check(!verify(message(op, randomBytes(32), wrapped), share, signature));
          check(!verify(message(op, nonce, randomBytes(256)), share, signature));
          check(!verify(message(op, nonce, wrapped), randomBytes(32), signature));
          check(!verify(message(op == Wire.CHECK ? Wire.UNLOCK : Wire.CHECK, nonce, wrapped), share, signature));
          s.getOutputStream().write(0);
          check(in.read() == -1);
        } finally { Arrays.fill(share, (byte) 0); }
      }, () -> {
        try (Wire wire = new Wire(pc)) {
          noSigning(wire);
          check(wire.beginAt(local, op, key) == 1);
          rejects(IllegalStateException.class, () -> wire.statusAt(local, key));
          check(wire.biometricMillis() > 0 && wire.biometricMillis() <= 40000);
          byte[] share = wire.unwrap(decryptor());
          try {
            check(Arrays.equals(sample, share));
            byte[] copy = wire.signingInput();
            check(Arrays.equals(copy, message(op, nonce, wrapped)));
            Arrays.fill(copy, (byte) 0);
            Signature sign = Signature.getInstance("SHA256withECDSA");
            sign.initSign(signing.getPrivate());
            sign.update(wire.signingInput());
            sign.update(share);
            byte[] signature = sign.sign();
            check(wire.finish(signature, share) == 0);
            rejects(IllegalStateException.class, () -> wire.finish(signature, share));
            noSigning(wire);
          } finally { Arrays.fill(share, (byte) 0); }
        }
      });
    } finally { Arrays.fill(sample, (byte) 0); }
  }

  static void inputChecks(Peer pc, String base, String pin) throws Exception {
    check(pc.username.equals("user") && pc.host.equals("PC"));
    check(pc.shortPin().length() == 12);
    for (String bad : new String[]{base.replace("unlock3", "unlock1"),
        base.replace("unlock3", "unlock2"), base.replace("|24", "|31"),
        base.replace("|24", "|7"), base.replace("|24", ""),
        base.replace("192.168.10.255", "192.168.12.255"),
        base.replace("192.168.10.21", "8.8.8.8"),
        base.replace("020102030405", "010203040506"),
        base.replace("UEM", "Cg"), base.replace(pin, "UA"), base + "|"})
      rejects(IllegalArgumentException.class, () -> new Peer(bad));
    rejects(IllegalArgumentException.class, () -> Peer.parse(base, new byte[32]));
    byte[] pair = randomBytes(32), pub = publicKeys(), issued = new byte[32];
    pub[0] = 4;
    try (Wire wire = new Wire(pc)) {
      for (int op : new int[]{0, 1, Wire.PAIR, Wire.STATUS, 255})
        rejects(IllegalArgumentException.class, () -> wire.beginAt(local, op, key));
      rejects(IllegalArgumentException.class, () -> wire.statusAt(local, null));
      rejects(IllegalArgumentException.class, () -> wire.pairAt(local, pair, pub, pair));
      rejects(IllegalArgumentException.class, () -> wire.pairAt(local, pair, new byte[65], issued));
      rejects(IllegalArgumentException.class, () -> wire.pairAt(local, pair, Arrays.copyOf(pub, 65), issued));
      rejects(IllegalArgumentException.class, () -> wire.pairAt(local, pair, Arrays.copyOf(pub, 320), issued));
      rejects(IllegalArgumentException.class, () -> wire.pairAt(local, pair, Arrays.copyOf(pub, 322), issued));
      rejects(IllegalArgumentException.class, () -> wire.pairAt(local, new byte[31], pub, issued));
      rejects(IllegalArgumentException.class, () -> wire.pairAt(local, pair, pub, new byte[33]));
      noSigning(wire);
    }
  }

  public static void main(String[] args) throws Exception {
    local = InetAddress.getByAddress(new byte[]{127, 0, 0, 1});
    char[] pass = "loopback-only".toCharArray();
    KeyStore ks = KeyStore.getInstance("PKCS12");
    try (InputStream file = new FileInputStream(args[0])) { ks.load(file, pass); }
    KeyManagerFactory keys = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm());
    keys.init(ks, pass);
    SSLContext ctx = SSLContext.getInstance("TLSv1.3");
    ctx.init(keys.getKeyManagers(), null, null);
    byte[] cert = ks.getCertificate("fixture").getEncoded();
    String pin = Peer.encode(MessageDigest.getInstance("SHA-256").digest(cert));
    String base = "yaolink-unlock3|192.168.10.21|" + pin + "|-|UEM|dXNlcg|020102030405|192.168.10.255|24";
    Peer pc = new Peer(base);
    KeyPairGenerator ec = KeyPairGenerator.getInstance("EC");
    ec.initialize(new java.security.spec.ECGenParameterSpec("secp256r1"));
    signing = ec.generateKeyPair();
    KeyPairGenerator rsa = KeyPairGenerator.getInstance("RSA");
    rsa.initialize(new RSAKeyGenParameterSpec(2048, RSAKeyGenParameterSpec.F4));
    wrapping = rsa.generateKeyPair();
    inputChecks(pc, base, pin);
    try (SSLServerSocket listener = (SSLServerSocket) ctx.getServerSocketFactory().createServerSocket(
        Wire.PORT, 10, local)) {
      server = listener;
      server.setSoTimeout(5000);
      trustFailure(new Peer(base.replace(pin, Peer.encode(new byte[32]))));
      trustFailure(new Peer(base.replace("192.168.10.21", "192.168.10.22")));
      nonSigning(pc, Wire.STATUS, 1);
      for (int op : new int[]{Wire.CHECK, Wire.UNLOCK}) {
        for (int status : new int[]{0, 2, 3, 4, 5, 6, 7, 255}) nonSigning(pc, op, status);
        oneShot(pc, op);
      }
      for (int length : new int[]{-1, 0, 7, 73}) bounds(pc, length, 32);
      for (int length : new int[]{0, 31, 33}) bounds(pc, 70, length);
      for (int length : new int[]{31, 32, 287}) truncated(pc, length);
      wrongEnvelope(pc, Wire.CHECK, 32);
      wrongEnvelope(pc, Wire.UNLOCK, 31);
      partialPair(pc);
    }
    check(new Wire(pc).statusAt(local, key) == -1);
    rejects(IOException.class, () -> new Wire(pc).beginAt(local, Wire.CHECK, key));
    System.out.println("PASS  TLS pin/SAN, QR and frame bounds, non-ready and partial replies, "
        + "OAEP envelopes and one-use signatures bound to operation, nonce, ciphertext and share.");
  }
}

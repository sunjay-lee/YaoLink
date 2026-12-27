package cn.yaolink.unlock;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.cert.CertificateException;
import java.security.cert.X509Certificate;
import java.util.Arrays;
import java.util.concurrent.*;
import javax.crypto.Mac;
import javax.crypto.SecretKey;
import javax.crypto.spec.SecretKeySpec;
import javax.net.ssl.*;

// One authenticated operation per TLS connection. No retries, redirects,
// proxies or session reuse. Only CHECK and UNLOCK can enter the signing state.
final class Wire implements AutoCloseable {
  static final int CHECK = 2, UNLOCK = 3, STATUS = 4, PAIR = 5, PORT = 39829;
  private static final byte[] DOMAIN = "YaoLinkUnlock-v3".getBytes(StandardCharsets.US_ASCII);
  private static final ScheduledExecutorService timers =
      Executors.newSingleThreadScheduledExecutor(r -> {
        Thread t = new Thread(r, "YaoLink deadline");
        t.setDaemon(true);
        return t;
      });

  private enum Phase { NEW, REQUEST, PROMPT, SENDING, CLOSED }
  private final Socket transport = new Socket(Proxy.NO_PROXY);
  private final Peer peer;
  private Phase phase = Phase.NEW;
  private ScheduledFuture<?> deadline;
  private long promptStarted;
  private byte[] input;
  private SSLSocket channel;
  private DataInputStream in;
  private DataOutputStream out;

  interface Binding {
    void bind(Socket socket, Peer target) throws IOException;
    void verify() throws IOException;
    void verifyConnected(Socket socket, Peer target) throws IOException;
    int unavailable(IOException error) throws IOException;
  }

  private final Binding binding;

  // The one-argument form is for JVM loopback fixtures only. Peer.ip is
  // private IPv4 and therefore cannot use this unbound path.
  Wire(Peer peer) { this(peer, null); }

  Wire(Peer peer, Binding binding) {
    this.peer = peer;
    this.binding = binding;
  }

  private void checkLan() throws IOException {
    if (binding != null) binding.verifyConnected(transport, peer);
  }

  private void attach(InetAddress address) throws IOException {
    if (binding == null) {
      if (!address.isLoopbackAddress()) throw new IOException("Missing local network binding");
      return;
    }
    if (!peer.ip.equals(address)) throw new IOException("Unexpected peer");
    binding.bind(transport, peer);
  }

  // No monitor is held across network I/O: closing from the Activity or
  // timer must also interrupt a blocked connect, handshake, read or write.
  @Override public void close() {
    SSLSocket wrapped;
    synchronized (this) {
      if (phase == Phase.CLOSED) return;
      phase = Phase.CLOSED;
      if (deadline != null) deadline.cancel(false);
      if (input != null) Arrays.fill(input, (byte) 0);
      wrapped = channel;
      channel = null;
    }
    try { transport.close(); } catch (IOException ignored) {}
    // Release the TLS provider's native resources off the Activity thread.
    if (wrapped != null) timers.execute(() -> {
      try { wrapped.close(); } catch (IOException ignored) {}
    });
  }

  private synchronized void start() {
    if (phase != Phase.NEW) throw new IllegalStateException("Wire is single use");
    phase = Phase.REQUEST;
    deadline = timers.schedule(() -> {
      synchronized (Wire.this) {
        if (phase == Phase.REQUEST) close();
      }
    }, 8, TimeUnit.SECONDS);
  }

  private synchronized void prompt(byte[] message) throws IOException {
    if (phase != Phase.REQUEST) throw new SocketException("Connection closed");
    deadline.cancel(false);
    input = message;
    promptStarted = System.nanoTime();
    phase = Phase.PROMPT;
    deadline = timers.schedule(this::close, 45, TimeUnit.SECONDS);
  }

  // Count from receipt of the challenge. Reserve five seconds of the
  // server's 45-second budget for returning the authenticated response.
  synchronized long biometricMillis() {
    if (phase != Phase.PROMPT) return 0;
    return Math.max(0L, 40000L - TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - promptStarted));
  }

  private void requirePrompt() {
    if (phase == Phase.PROMPT && System.nanoTime() - promptStarted >= TimeUnit.SECONDS.toNanos(45))
      close();
    if (phase != Phase.PROMPT) throw new IllegalStateException("No active signing request");
  }

  synchronized byte[] signingInput() throws IOException {
    requirePrompt();
    checkLan();
    return input.clone();
  }

  synchronized byte[] unwrap(javax.crypto.Cipher cipher) throws Exception {
    requirePrompt();
    checkLan();
    int n = DOMAIN.length + 1;
    byte[] raw = cipher.doFinal(input, n + 32, 256);
    try {
      Peer.check(raw.length == n + 32);
      Peer.check(MessageDigest.isEqual(Arrays.copyOf(raw, n), Arrays.copyOf(input, n)));
      int nonzero = 0;
      for (int i = n; i < raw.length; i++) nonzero |= raw[i];
      Peer.check(nonzero != 0);
      requirePrompt();
      return Arrays.copyOfRange(raw, n, raw.length);
    } finally {
      Arrays.fill(raw, (byte) 0);
    }
  }

  int finish(byte[] signature, byte[] share) throws Exception {
    synchronized (this) {
      requirePrompt();
      phase = Phase.SENDING; // Consume the authorization even if the write fails.
    }
    try {
      Peer.check(signature != null && signature.length >= 8 && signature.length <= 72);
      Peer.check(share != null && share.length == 32);
      checkLan();
      out.writeByte(signature.length);
      out.write(signature);
      out.write(share);
      out.flush();
      int result = in.readUnsignedByte();
      checkLan();
      return result;
    } finally {
      close();
    }
  }

  private void verify(X509Certificate cert) throws CertificateException {
    try {
      cert.checkValidity();
      boolean matches = false;
      for (java.util.List<?> n : cert.getSubjectAlternativeNames()) {
        if (Integer.valueOf(7).equals(n.get(0))
            && peer.ip.getHostAddress().equals(n.get(1))) matches = true;
      }
      if (!matches) throw new CertificateException();
      byte[] digest = MessageDigest.getInstance("SHA-256").digest(cert.getEncoded());
      if (!MessageDigest.isEqual(digest, Peer.decode(peer.pin))) throw new CertificateException();
    } catch (Exception e) {
      throw new CertificateException("Untrusted YaoLink peer", e);
    }
  }

  int status(SecretKey key) throws Exception { return statusAt(peer.ip, key); }
  int statusAt(InetAddress addr, SecretKey key) throws Exception {
    return request(addr, STATUS, key, null, null);
  }

  int pair(byte[] secret, byte[] publicKey, byte[] issued) throws Exception {
    return pairAt(peer.ip, secret, publicKey, issued);
  }

  int pairAt(InetAddress addr, byte[] secret, byte[] publicKey, byte[] issued) throws Exception {
    Peer.check(secret != null && secret.length == 32 && issued != null && issued.length == 32
        && secret != issued && publicKey != null && publicKey.length == 321 && publicKey[0] == 4);
    Arrays.fill(issued, (byte) 0);
    return request(addr, PAIR, new SecretKeySpec(secret, "HmacSHA256"), publicKey.clone(), issued);
  }

  int begin(int op, SecretKey key) throws Exception { return beginAt(peer.ip, op, key); }
  int beginAt(InetAddress addr, int op, SecretKey key) throws Exception {
    Peer.check(op == CHECK || op == UNLOCK);
    return request(addr, op, key, null, null);
  }

  private int request(InetAddress addr, int op, SecretKey key, byte[] publicKey, byte[] issued)
      throws Exception {
    Peer.check(addr != null && key != null);
    start();
    boolean keep = false;
    try {
      SSLContext tls = SSLContext.getInstance("TLSv1.3");
      tls.init(null, new TrustManager[]{new X509TrustManager() {
        public X509Certificate[] getAcceptedIssuers() { return new X509Certificate[0]; }
        public void checkClientTrusted(X509Certificate[] chain, String authType)
            throws CertificateException { throw new CertificateException(); }
        public void checkServerTrusted(X509Certificate[] chain, String authType)
            throws CertificateException {
          if (chain == null || chain.length < 1) throw new CertificateException();
          verify(chain[0]);
        }
      }}, null);
      // Bind failures and local-network denials must never trigger a wake.
      attach(addr);
      try {
        transport.connect(new InetSocketAddress(addr, PORT), op == STATUS ? 1200 : 4500);
      } catch (SecurityException denied) {
        if (binding != null) binding.unavailable(new IOException(denied));
        throw denied;
      } catch (IOException unavailable) {
        // A TCP timeout is meaningful only while the same local route is
        // still valid. Propagate permission, routing and cancellation errors.
        if (binding != null) binding.verify();
        int state = 0;
        if (binding != null) state = binding.unavailable(unavailable);
        else if (unavailable instanceof SocketTimeoutException || unavailable instanceof ConnectException)
          state = -1;
        synchronized (this) {
          if (op == STATUS && phase == Phase.REQUEST && (state == -1 || state == -4)) return state;
        }
        throw unavailable;
      }
      checkLan();
      transport.setSoTimeout(6500);
      SSLSocket socket = (SSLSocket) tls.getSocketFactory().createSocket(
          transport, addr.getHostAddress(), PORT, true);
      synchronized (this) {
        if (phase != Phase.REQUEST) {
          socket.close();
          throw new SocketException("Connection closed");
        }
        channel = socket;
      }
      socket.setEnabledProtocols(new String[]{"TLSv1.3"});
      socket.setSoTimeout(6500);
      checkLan();
      socket.startHandshake();
      verify((X509Certificate) socket.getSession().getPeerCertificates()[0]);
      in = new DataInputStream(socket.getInputStream());
      out = new DataOutputStream(socket.getOutputStream());
      byte[] challenge = new byte[32];
      in.readFully(challenge);
      Mac proof = Mac.getInstance("HmacSHA256");
      proof.init(key); // Works with non-exportable Android Keystore keys.
      proof.update(challenge);
      proof.update((byte) op);
      if (op == PAIR) proof.update(publicKey);
      byte[] tag = proof.doFinal();
      try {
        checkLan();
        out.writeByte(op);
        out.write(tag);
        if (op == PAIR) out.write(publicKey);
        out.flush();
      } finally {
        Arrays.fill(tag, (byte) 0);
      }
      int reply = in.readUnsignedByte();
      checkLan();
      if (op == PAIR && reply == 0) {
        byte[] fresh = new byte[32];
        try {
          in.readFully(fresh);
          checkLan();
          System.arraycopy(fresh, 0, issued, 0, fresh.length);
        } finally {
          Arrays.fill(fresh, (byte) 0);
        }
      } else if ((op == CHECK || op == UNLOCK) && reply == 1) {
        byte[] message = Arrays.copyOf(DOMAIN, DOMAIN.length + 1 + 32 + 256);
        message[DOMAIN.length] = (byte) op;
        in.readFully(message, DOMAIN.length + 1, 32 + 256);
        checkLan();
        prompt(message);
        keep = true;
      }
      return reply;
    } finally {
      if (!keep) close();
    }
  }
}

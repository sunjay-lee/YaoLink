package cn.yaolink.unlock;

import android.content.SharedPreferences;
import android.os.Build;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyInfo;
import android.security.keystore.KeyProperties;
import android.security.keystore.KeyProtection;
import java.io.IOException;
import java.math.BigInteger;
import java.net.InetAddress;
import java.security.Key;
import java.security.KeyFactory;
import java.security.KeyPairGenerator;
import java.security.KeyStore;
import java.security.KeyStoreException;
import java.security.MessageDigest;
import java.security.PrivateKey;
import java.security.Signature;
import java.security.cert.Certificate;
import java.security.interfaces.ECPublicKey;
import java.security.interfaces.RSAPublicKey;
import java.security.spec.ECGenParameterSpec;
import java.security.spec.ECPoint;
import java.security.spec.MGF1ParameterSpec;
import java.security.spec.RSAKeyGenParameterSpec;
import java.util.Arrays;
import javax.crypto.Cipher;
import javax.crypto.SecretKey;
import javax.crypto.spec.OAEPParameterSpec;
import javax.crypto.spec.PSource;

// SharedPreferences contains only public pairing and network metadata plus
// the last UI status. All three device keys are managed by AndroidKeyStore.
final class Vault {
  private static final String STORE = "AndroidKeyStore";
  private static final String DECRYPT = "YaoLinkUnlock-v3-decrypt";
  private static final String SIGNING = "YaoLinkUnlock-v3-signing";
  private static final String STATUS = "YaoLinkUnlock-v3-status";
  private static final String PEER = "peerV3", ROUTER = "routerV3", ADDRESS = "addressV3";
  private static final String LAST = "lastCheckV3";
  private static final String[] ALIASES = {
      DECRYPT, SIGNING, STATUS,
      "YaoLinkUnlock-v2-signing", "YaoLinkUnlock-v2-status",
      "YaoLinkUnlock-v1-probe", "YaoLinkUnlock-v1-a",
      "YaoLinkUnlock-v1-b", "YaoLinkUnlock-v1-status"
  };
  private final SharedPreferences data;
  private boolean prepared;

  Vault(SharedPreferences data) {
    this.data = data;
    // An upgrade starts a new pairing. Remove orphaned aliases even when
    // no metadata survived. Never open or import an earlier preview's data.
    if (!bound()) {
      try { erase(); } catch (Exception ignored) { /* prepare retries before key generation */ }
    }
  }

  // Read public metadata without creating a key, starting setup, or
  // removing any legacy key. Only used by the native control dialog.
  static String pairedTarget(SharedPreferences prefs) {
    if (!prefs.contains(ADDRESS) || !prefs.contains(ROUTER)) return "";
    try {
      Peer p = new Peer(prefs.getString(PEER, ""));
      return p.host + " · " + p.ip.getHostAddress();
    } catch (Exception ignored) { return ""; }
  }

  // Display hint only. Never construct the vault (or clean up orphan keys)
  // while the main app is reading its control panel.
  static boolean isReady(SharedPreferences prefs) {
    try {
      int last = prefs.getInt(LAST, -1);
      return last >= 0 && last <= 2 && !pairedTarget(prefs).isEmpty();
    } catch (ClassCastException badMetadata) { return false; }
  }

  boolean bound() { return data.contains(PEER) && data.contains(ROUTER) && data.contains(ADDRESS); }
  Peer peer() throws Exception {
    if (!bound()) throw new KeyStoreException("Pairing missing");
    return new Peer(data.getString(PEER, ""));
  }
  String router() { return data.getString(ROUTER, ""); }
  String address() { return data.getString(ADDRESS, ""); }
  int lastCheck() { return bound() ? data.getInt(LAST, -1) : -1; }
  void checked(int mode) {
    if (bound()) data.edit().putInt(LAST, mode).apply();
  }

  private static KeyStore store() throws Exception {
    KeyStore keys = KeyStore.getInstance(STORE);
    keys.load(null);
    return keys;
  }

  synchronized void erase() throws Exception {
    prepared = false;
    Exception failure = null;
    try {
      KeyStore keys = store();
      for (String alias : ALIASES) {
        try {
          if (keys.containsAlias(alias)) keys.deleteEntry(alias);
        } catch (Exception e) { failure = e; }
      }
    } catch (Exception e) { failure = e; }
    if (!data.edit().clear().commit()) throw new IOException("Pairing storage cleanup failed");
    if (failure != null) throw failure;
  }

  private void discard(Exception cause) {
    try { erase(); } catch (Exception cleanup) { cause.addSuppressed(cleanup); }
  }

  synchronized void prepare() throws Exception {
    if (bound()) throw new KeyStoreException("Already paired");
    erase();
    try {
      KeyPairGenerator rsa = KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_RSA, STORE);
      KeyGenParameterSpec.Builder spec = new KeyGenParameterSpec.Builder(DECRYPT, KeyProperties.PURPOSE_DECRYPT)
          .setKeySize(2048)
          .setAlgorithmParameterSpec(new RSAKeyGenParameterSpec(2048, RSAKeyGenParameterSpec.F4))
          .setDigests(KeyProperties.DIGEST_SHA256)
          .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_RSA_OAEP)
          .setUserAuthenticationRequired(true)
          .setUserAuthenticationParameters(0, KeyProperties.AUTH_BIOMETRIC_STRONG)
          .setInvalidatedByBiometricEnrollment(true);
      if (Build.VERSION.SDK_INT >= 35) spec.setMgf1Digests(KeyProperties.DIGEST_SHA1);
      rsa.initialize(spec.build());
      rsa.generateKeyPair();
      decryptionKey(store()); // Check hardware policy before registering this phone.

      KeyPairGenerator ec = KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, STORE);
      ec.initialize(new KeyGenParameterSpec.Builder(SIGNING, KeyProperties.PURPOSE_SIGN)
          .setAlgorithmParameterSpec(new ECGenParameterSpec("secp256r1"))
          .setDigests(KeyProperties.DIGEST_SHA256)
          .setUserAuthenticationRequired(false)
          .build());
      ec.generateKeyPair();
      deviceKey(store(), SIGNING, KeyProperties.KEY_ALGORITHM_EC);
      prepared = true;
    } catch (Exception e) {
      discard(e);
      throw e;
    }
  }

  private static void requireOpaque(Key key) throws KeyStoreException {
    byte[] raw = key.getEncoded();
    if (raw != null) {
      Arrays.fill(raw, (byte) 0);
      throw new KeyStoreException("Exportable key rejected");
    }
  }

  private static PrivateKey deviceKey(KeyStore keys, String alias, String algorithm) throws Exception {
    Key key = keys.getKey(alias, null);
    if (!(key instanceof PrivateKey) || !algorithm.equalsIgnoreCase(key.getAlgorithm()))
      throw new KeyStoreException("Device key missing");
    requireOpaque(key);
    return (PrivateKey) key;
  }

  @SuppressWarnings("deprecation")
  private static boolean hardwareBacked(KeyInfo info) {
    if (Build.VERSION.SDK_INT < 31) return info.isInsideSecureHardware();
    int level = info.getSecurityLevel();
    return level == KeyProperties.SECURITY_LEVEL_TRUSTED_ENVIRONMENT
        || level == KeyProperties.SECURITY_LEVEL_STRONGBOX;
  }

  private static PrivateKey decryptionKey(KeyStore keys) throws Exception {
    PrivateKey key = deviceKey(keys, DECRYPT, KeyProperties.KEY_ALGORITHM_RSA);
    KeyInfo info = KeyFactory.getInstance(KeyProperties.KEY_ALGORITHM_RSA, STORE)
        .getKeySpec(key, KeyInfo.class);
    int validity = info.getUserAuthenticationValidityDurationSeconds();
    if (!hardwareBacked(info) || !info.isUserAuthenticationRequirementEnforcedBySecureHardware()
        || !info.isUserAuthenticationRequired()
        || info.getUserAuthenticationType() != KeyProperties.AUTH_BIOMETRIC_STRONG
        || (validity != -1 && validity != 0) || !info.isInvalidatedByBiometricEnrollment()
        || info.getKeySize() != 2048 || info.getPurposes() != KeyProperties.PURPOSE_DECRYPT)
      throw new KeyStoreException("Hardware-enforced per-operation biometric key required");
    return key;
  }

  // A fresh operation for each BiometricPrompt. The caller uses only the
  // authenticated CryptoObject's Cipher and clears its plaintext immediately.
  synchronized Cipher decryptor() throws Exception {
    if (!prepared && !bound()) throw new KeyStoreException("Pairing missing");
    PrivateKey key = decryptionKey(store());
    Cipher cipher = Cipher.getInstance("RSA/ECB/OAEPPadding");
    cipher.init(Cipher.DECRYPT_MODE, key, new OAEPParameterSpec(
        "SHA-256", "MGF1", MGF1ParameterSpec.SHA1, PSource.PSpecified.DEFAULT));
    return cipher;
  }

  // The biometric gate belongs to the RSA operation. The independent
  // signature binds its result to the current request without a second prompt.
  synchronized Signature signer() throws Exception {
    if (!prepared && !bound()) throw new KeyStoreException("No signing identity");
    PrivateKey key = deviceKey(store(), SIGNING, KeyProperties.KEY_ALGORITHM_EC);
    Signature operation = Signature.getInstance("SHA256withECDSA");
    operation.initSign(key);
    return operation;
  }

  private static void unsigned(byte[] out, int offset, int length, BigInteger value) {
    Peer.check(value.signum() >= 0 && value.bitLength() <= 8 * length);
    byte[] bytes = value.toByteArray();
    try {
      int n = Math.min(bytes.length, length);
      System.arraycopy(bytes, bytes.length - n, out, offset + length - n, n);
    } finally { Arrays.fill(bytes, (byte) 0); }
  }

  // SEC1 uncompressed P-256 point (65) followed by the fixed-width unsigned
  // RSA-2048 modulus (256). The protocol fixes the RSA exponent to 65537.
  synchronized byte[] publicKey() throws Exception {
    if (!prepared && !bound()) throw new KeyStoreException("Pairing missing");
    KeyStore keys = store();
    Certificate signing = keys.getCertificate(SIGNING);
    Certificate decrypt = keys.getCertificate(DECRYPT);
    if (signing == null || !(signing.getPublicKey() instanceof ECPublicKey)
        || decrypt == null || !(decrypt.getPublicKey() instanceof RSAPublicKey))
      throw new KeyStoreException("Device certificates missing");
    ECPublicKey ec = (ECPublicKey) signing.getPublicKey();
    RSAPublicKey rsa = (RSAPublicKey) decrypt.getPublicKey();
    Peer.check(ec.getParams().getCurve().getField().getFieldSize() == 256
        && rsa.getModulus().bitLength() == 2048
        && rsa.getPublicExponent().equals(RSAKeyGenParameterSpec.F4));
    ECPoint point = ec.getW();
    byte[] result = new byte[321];
    result[0] = 4;
    unsigned(result, 1, 32, point.getAffineX());
    unsigned(result, 33, 32, point.getAffineY());
    unsigned(result, 65, 256, rsa.getModulus());
    return result;
  }

  private static final class StatusImport implements SecretKey {
    private static final long serialVersionUID = 1L;
    private final transient byte[] raw;
    StatusImport(byte[] raw) { this.raw = raw; }
    @Override public String getAlgorithm() { return KeyProperties.KEY_ALGORITHM_HMAC_SHA256; }
    @Override public String getFormat() { return "RAW"; }
    @Override public byte[] getEncoded() { return raw; }
  }

  private static SecretKey readStatusKey(KeyStore keys) throws Exception {
    Key key = keys.getKey(STATUS, null);
    if (!(key instanceof SecretKey)
        || !KeyProperties.KEY_ALGORITHM_HMAC_SHA256.equalsIgnoreCase(key.getAlgorithm()))
      throw new KeyStoreException("Status key missing");
    requireOpaque(key);
    return (SecretKey) key;
  }

  synchronized void checkIdentity() throws Exception {
    if (!bound()) throw new KeyStoreException("Pairing missing");
    KeyStore keys = store();
    decryptionKey(keys);
    deviceKey(keys, SIGNING, KeyProperties.KEY_ALGORITHM_EC);
    readStatusKey(keys);
  }

  synchronized SecretKey statusKey() throws Exception {
    if (!bound()) throw new KeyStoreException("Pairing missing");
    return readStatusKey(store());
  }

  synchronized void savePair(Peer p, byte[] status, String router, String address) throws Exception {
    boolean saving = prepared && !bound();
    try {
      Peer.check(saving && p != null && status != null && status.length == 32);
      Peer.check(!MessageDigest.isEqual(status, new byte[32]));
      Peer.check(address != null && router != null);
      InetAddress phone = Peer.address(address);
      Peer.check(!phone.equals(p.ip));
      // A Wi-Fi LAN with no default route has an explicit empty gateway.
      if (!router.isEmpty()) {
        InetAddress gateway = Peer.address(router);
        Peer.check(!gateway.equals(phone) && !gateway.equals(p.ip));
      }
      KeyStore keys = store();
      decryptionKey(keys);
      deviceKey(keys, SIGNING, KeyProperties.KEY_ALGORITHM_EC);
      keys.setEntry(STATUS, new KeyStore.SecretKeyEntry(new StatusImport(status)),
          new KeyProtection.Builder(KeyProperties.PURPOSE_SIGN)
              .setDigests(KeyProperties.DIGEST_SHA256)
              .setUserAuthenticationRequired(false)
              .build());
      readStatusKey(keys);
      if (!data.edit().clear().putString(PEER, p.metadata).putString(ROUTER, router)
          .putString(ADDRESS, address).commit())
        throw new IOException("Pairing storage failed");
      prepared = false;
    } catch (Exception e) {
      if (saving) discard(e);
      throw e;
    } finally {
      if (status != null) Arrays.fill(status, (byte) 0);
    }
  }
}

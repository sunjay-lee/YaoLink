package cn.yaolink.lan;

import java.security.*;
import java.security.interfaces.ECKey;
import java.security.spec.ECParameterSpec;

// Test-only provider to model a non-exportable key. Conscrypt pre-hashes the TLS
// transcript. All signing is delegated to JDK SunEC with a temporary test key.
@SuppressWarnings("deprecation")
public final class SigningProvider extends Provider {
  public SigningProvider() {
    super("FixtureKeystore", "1.0", "Only for loopback compatibility tests");
    put("Signature.NONEwithECDSA", Raw.class.getName());
    put("Signature.NONEwithECDSA SupportedKeyClasses", Opaque.class.getName());
  }

  public static final class Opaque implements PrivateKey, ECKey {
    final PrivateKey testKey;

    public Opaque(PrivateKey key) {
      testKey = key;
    }

    public ECParameterSpec getParams() {
      return ((ECKey) testKey).getParams();
    }

    public String getAlgorithm() {
      return "EC";
    }

    public byte[] getEncoded() {
      return null;
    }

    public String getFormat() {
      return null;
    }
  }

  public static final class Raw extends SignatureSpi {
    Signature delegate;

    protected void engineInitSign(PrivateKey key) throws InvalidKeyException {
      if (!(key instanceof Opaque)) throw new InvalidKeyException();
      if (!Boolean.getBoolean("allowDigestNone")) {
        System.err.println("FIXTURE_DIGEST_NONE_NOT_AUTHORIZED");
        throw new InvalidKeyException("digest not authorized by simulated key policy");
      }
      try {
        delegate = Signature.getInstance("NONEwithECDSA", "SunEC");
        delegate.initSign(((Opaque) key).testKey);
      } catch (GeneralSecurityException e) {
        throw new InvalidKeyException(e);
      }
    }

    protected void engineUpdate(byte b) throws SignatureException {
      delegate.update(b);
    }

    protected void engineUpdate(byte[] b, int off, int n) throws SignatureException {
      delegate.update(b, off, n);
    }

    protected byte[] engineSign() throws SignatureException {
      return delegate.sign();
    }

    protected void engineInitVerify(PublicKey key) throws InvalidKeyException {
      throw new InvalidKeyException();
    }

    protected boolean engineVerify(byte[] sig) {
      throw new UnsupportedOperationException();
    }

    protected void engineSetParameter(String name, Object o) {
      throw new UnsupportedOperationException();
    }

    protected Object engineGetParameter(String name) {
      throw new UnsupportedOperationException();
    }
  }
}

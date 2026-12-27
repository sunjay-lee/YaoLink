package android.system;
public class ErrnoException extends Exception {
  public final int errno;
  public ErrnoException(String operation, int code) { super(operation); errno = code; }
}

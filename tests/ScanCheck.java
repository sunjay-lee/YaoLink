package cn.yaolink.lan;

import com.google.zxing.*;
import java.awt.image.BufferedImage;
import java.io.File;
import java.security.cert.*;
import javax.imageio.ImageIO;
import javax.net.ssl.SSLException;

// Desktop portion of scanner integration tests. No real camera or phone is needed.
public class ScanCheck {
  public static void main(String[] args) throws Exception {
    for (int[] raw : new int[][] {{1280, 720}, {1280, 960}, {1920, 1080}, {640, 480}})
      for (int[] port :
          new int[][] {{536, 1288}, {691, 1258}, {1080, 1855}, {1680, 824}, {385, 385}})
        for (int angle : new int[] {0, 90, 180, 270}) {
          float[] v = PreviewGeometry.fill(raw[0], raw[1], angle, port[0], port[1]);
          double aspect = angle % 180 == 0 ? raw[0] / (double) raw[1] : raw[1] / (double) raw[0];
          if (Math.abs(port[0] * v[0] / (port[1] * v[1]) - aspect) > 1e-5
              || Math.min(v[0], v[1]) != 1.0f) throw new AssertionError("stretched preview");
        }
    if (!SecureLink.tlsIssue(new SSLException(new CertificateException("电脑密钥不匹配")))
            .startsWith("T01")
        || !SecureLink.tlsIssue(new SSLException(new CertificateExpiredException()))
            .startsWith("T02")
        || !SecureLink.tlsIssue(new SSLException("PRIVATE_KEY_OPERATION_FAILED")).startsWith("K02")
        || SecureLink.tlsIssue(new java.net.SocketTimeoutException()) != null)
      throw new AssertionError("TLS message selection");
    BufferedImage image = ImageIO.read(new File(args[0]));
    int w = image.getWidth(), h = image.getHeight();
    RGBLuminanceSource pixels = new RGBLuminanceSource(w, h, image.getRGB(0, 0, w, h, null, 0, w));
    System.out.print(PairCode.read(pixels, false));
  }
}

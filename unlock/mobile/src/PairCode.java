package cn.yaolink.unlock;

import com.google.zxing.*;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;
import java.util.Collections;

// A dense pattern can mislead the finder scan in one orientation. Reuse the
// thresholded bit matrix, not a second full-size camera image.
final class PairCode {
  static String read(LuminanceSource pixels, boolean gallery) throws ReaderException {
    BinaryBitmap image = new BinaryBitmap(new HybridBinarizer(pixels));
    QRCodeReader reader = new QRCodeReader();
    try {
      return reader.decode(image).getText();
    } catch (ReaderException missed) {
      image.getBlackMatrix().rotate90();
      try {
        return reader.decode(image).getText();
      } catch (ReaderException again) {
        if (!gallery) throw again;
        // A tightly cropped, axis-aligned screenshot need not have camera margins.
        image.getBlackMatrix().rotate90();
        image.getBlackMatrix().rotate180();
        return reader
            .decode(image, Collections.singletonMap(DecodeHintType.PURE_BARCODE, Boolean.TRUE))
            .getText();
      }
    }
  }
}

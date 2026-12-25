package cn.yaolink.lan;

import com.google.zxing.*;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;
import java.awt.image.BufferedImage;
import java.nio.file.*;
import javax.imageio.ImageIO;

// Each comparison uses the full expected payload, not just the protocol marker.
public class QRBatch {
    public static void main(String[] args) throws Exception {
        int baseline = 0, reads = 0;
        for (int i = 0; i < 400; i++) {
            Path dir = Path.of(args[0]);
            String name = String.format(java.util.Locale.ROOT,"%03d",i);
            String want = Files.readString(dir.resolve(name+".txt"));
            BufferedImage im = ImageIO.read(dir.resolve(name+".png").toFile());
            int n = im.getWidth();
            if (im.getHeight() != n) throw new AssertionError();
            int[] rgb = im.getRGB(0, 0, n, n, null, 0, n);
            for (int turn = 0; turn < 4; turn++) {
                var src = new RGBLuminanceSource(n, n, rgb);
                if (turn == 0) {
                    try {
                        var bitmap = new BinaryBitmap(new HybridBinarizer(src));
                        if (new QRCodeReader().decode(bitmap).getText().equals(want)) baseline++;
                    } catch (ReaderException ignored) {}
                }
                if (!PairCode.read(src, false).equals(want)) throw new AssertionError(name);
                reads++;
                int[] rotated = new int[rgb.length];
                for (int y = 0; y < n; y++)
                    for (int x = 0; x < n; x++) rotated[x*n+n-1-y] = rgb[y*n+x];
                rgb = rotated;
            }
        }
        System.out.println("Baseline "+baseline+"/400, all rotations "+reads+"/1600");
    }
}

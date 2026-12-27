package cn.yaolink.unlock;

import com.google.zxing.*;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;

final class QrRead {
  public static void main(String[] args) throws Exception {
    DataInputStream in = new DataInputStream(new BufferedInputStream(System.in));
    int count = 0;
    for (int entry = 0; entry < 24; entry++) {
      byte[] expected = new byte[in.readUnsignedShort()];
      in.readFully(expected);
      String code = new String(expected, StandardCharsets.US_ASCII);
      int n = 272;
      byte[] frame = new byte[n*n];
      in.readFully(frame);
      for (int rotation = 0; rotation < 4; rotation++) {
        PlanarYUVLuminanceSource src = new PlanarYUVLuminanceSource(frame, n, n, 0, 0, n, n, false);
        String text = PairCode.read(src, false);
        if (!text.equals(code)) throw new AssertionError("QR mismatch");
        Peer p = Peer.parse(text, new byte[32]);
        if (!p.username.startsWith("测试用户") || p.mac == null || p.prefix != 24) throw new AssertionError("Bad QR metadata");
        ++count;
        byte[] next = new byte[n*n];
        for (int x = 0; x < n; x++)
          for (int y = 0; y < n; y++) next[x*n+n-1-y] = frame[y*n+x];
        frame = next;
      }
    }
    System.out.println("PASS  " + count + " QR frames, 4 rotations, 272 px, Go QR → Java scanner.");
  }
}

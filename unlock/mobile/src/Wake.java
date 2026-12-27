package cn.yaolink.unlock;

import java.io.IOException;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.util.Arrays;

final class Wake {
  static void send(LocalLan lan, Peer peer) throws IOException {
    if (lan == null || peer == null || peer.mac == null || peer.broadcast == null) throw new LocalLan.Blocked("未确认本地 Wi-Fi。");
    byte[] bytes = peer.wakePacket();
    try {
      if (!LanPolicy.validPacket(peer.mac, bytes)) throw new LocalLan.Blocked("无效的网卡信息。");
      DatagramPacket packet = new DatagramPacket(bytes, bytes.length, peer.broadcast, 9);
      try (DatagramSocket socket = new DatagramSocket(null)) {
        lan.bind(socket, peer);
        socket.setBroadcast(true);
        for (int i = 0; i < 3; ++i) {
          lan.verifyDatagram(socket, peer);
          socket.send(packet);
        }
      }
    } catch (SecurityException e) {
      throw lan.denied();
    } catch (IOException e) {
      // Surface OS policy denials on send just like TCP denials. Never
      // translate a failed datagram into a new wake or retry.
      if (!(e instanceof LocalLan.Blocked)) lan.unavailable(e);
      throw e;
    } finally {
      Arrays.fill(bytes, (byte) 0);
    }
  }
}

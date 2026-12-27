package cn.yaolink.lan;

import java.io.*;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.security.cert.Certificate;
import javax.net.ssl.HttpsURLConnection;
import org.json.JSONObject;

final class SecureLink {
  String path;
  JSONObject sent, response;
  int calls;

  HttpsURLConnection connect(String path, boolean get) throws Exception {
    if (get) throw new AssertionError("Unexpected GET");
    this.path = path;
    calls++;
    return new HttpsURLConnection(URI.create("https://example.invalid/").toURL()) {
      private final ByteArrayOutputStream request = new ByteArrayOutputStream();
      @Override public OutputStream getOutputStream() { return request; }
      @Override public int getResponseCode() {
        sent = new JSONObject(request.toString(StandardCharsets.UTF_8));
        return 200;
      }
      @Override public InputStream getInputStream() {
        return new ByteArrayInputStream(response.toString().getBytes(StandardCharsets.UTF_8));
      }
      @Override public void connect() { throw new AssertionError("Network disabled"); }
      @Override public boolean usingProxy() { return false; }
      @Override public String getCipherSuite() { return ""; }
      @Override public Certificate[] getLocalCertificates() { return null; }
      @Override public Certificate[] getServerCertificates() { return null; }
      @Override public void disconnect() {}
    };
  }
}

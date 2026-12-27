package org.json;

import java.util.*;

// Test-only value transport. Do not test JSON serialization here. Object handles
// keep the exact types presented to PowerRequest by the platform on Android.
public final class JSONObject {
  private static final List<JSONObject> sent = new ArrayList<>();
  private final Map<String, Object> data = new HashMap<>();

  public JSONObject() {}
  public JSONObject(String handle) { data.putAll(sent.get(Integer.parseInt(handle)).data); }
  @Override public String toString() {
    sent.add(this);
    return Integer.toString(sent.size() - 1);
  }
  public boolean has(String key) { return data.containsKey(key); }
  public Object opt(String key) { return data.get(key); }
  public JSONObject optJSONObject(String key) { return (JSONObject) data.get(key); }
  public JSONObject put(String key, Object value) {
    if (value == null) data.remove(key);
    else data.put(key, value);
    return this;
  }
}

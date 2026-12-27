const $ = (id) => document.getElementById(id);
const shapes = {
  power: "M12 2v9M6.5 5.5a9 9 0 1 0 11 0",
  unlock: "M6 10h12a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2ZM7 10V7a5 5 0 0 1 9.7-1.7M12 14v3",
  refresh: "M20 4v6h-6M20 10A8.5 8.5 0 1 0 20 15",
  scan: "M3 8V3h5m8 0h5v5m0 8v5h-5M8 21H3v-5M3 12h18",
  menu: "M3 6h18M3 12h18M3 18h18",
  home: "M3 10l9-7 9 7v11h-6v-7H9v7H3Z",
  clip: "M8 5H5v16h14V5h-3M9 3h6v4H9zM9 12h6M9 16h4",
  arrow: "M5 12h14m-6-6 6 6-6 6",
  sliders: "M3 6h5m4 0h9M3 17h10m4 0h4M8 4v4h4V4zM13 15v4h4v-4z",
  upload: "M4 15v4q0 2 2 2h12q2 0 2-2v-4M12 16V3M6 9l6-6 6 6",
  transfer: "M3 7h18l-4-4M21 17H3l4 4",

  remote:
    "M3 15V6q0-3 3-3h12q3 0 3 3v11q0 3-3 3h-5M10 8v7l6-3.5ZM3 20h.2M3 16q4 0 4 4",
  compass: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M16.5 7.5l-3 6-6 3 3-6z",
  user: "M16 7a4 4 0 1 1-8 0 4 4 0 1 1 8 0M4 21v-2a8 6 0 0 1 16 0v2Z",
  history: "M3 10a9 9 0 1 1 1 7M3 5v5h5M12 7v5l4 2",
  hot: "M13 2c1 6-4 7-4 10-2-1-2-3-2-4-8 11 4 17 10 12 5-4 2-11 0-13 0 2-1 3-2 3 1-4-2-8-2-8Z",
  ranks: "M4 21V10h5v11M9 10V4h6v17M15 13h5v8M2 21h20",
  favorites: "M12 3l3 6 6.7 1-4.9 4.7 1.2 6.6-6-3.2-6 3.2 1.2-6.6L2.3 10 9 9Z",
  later: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l3.5 2",
  queue: "M3 5h18M3 12h10M3 19h8M16 11l6 4.5-6 4.5Z",
  more: "M5 11.8v.4m7-.4v.4m7-.4v.4",
  upRow: "M5 11l7-7 7 7M12 4v16",
  left: "M15 5l-7 7 7 7",
  list: "M3 5h18M3 12h11M3 19h9M17 11l5 4.5-5 4.5Z",
  close: "M6 6l12 12M6 18L18 6",
  find: "M17 17l5 5M18 10a8 8 0 1 1-16 0 8 8 0 1 1 16 0",
  play: "M7 4.5v15L20 12Z",
  pause: "M6 5h4v14H6zM14 5h4v14h-4z",
  stop: "M5 5h14v14H5z",
  next: "M5 5v14l11-7ZM18 5h1v14h-1Z",
  prev: "M19 5v14L8 12ZM5 5h1v14H5Z",
  volume: "M3 9h4l5-4v14l-5-4H3ZM16 8q4 4 0 8M19 5q7 7 0 14",
  mute: "M3 9h4l5-4v14l-5-4H3ZM16 9l6 6m-6 0 6-6",
  wide: "M3 9V4h6m6 0h6v5m0 6v5h-6m-6 0H3v-5",
  danmu: "M3 5h18v14H3ZM6 9h7m4 0h1M6 14h2m4 0h6",
  pc: "M2 4h20v13H2ZM8 21h8m-4 0v-4",
  down: "M5 12h14",
  up: "M5 12h14M12 5v14",
  exit: "M10 4H4v16h6M9 12h12m-5-5 5 5-5 5",
  caret: "M6 9l6 6 6-6",
  back: "M4 4v6h6M4 10a8.5 8.5 0 1 1 1 7",
  forward: "M20 4v6h-6m6 0a8.5 8.5 0 1 0-1 7",
  phone: "M6 2h12v20H6ZM11 18h2",
  check: "m4 12 5 5L20 6",
};
function icon(k) {
  return (
    '<svg aria-hidden="true" viewBox="0 0 24 24" width="24" height="24" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round" fill="' +
    (["play", "pause", "stop", "prev", "next"].includes(k)
      ? "currentColor"
      : "none") +
    '"><path d="' +
    shapes[k] +
    '"/></svg>'
  );
}
document
  .querySelectorAll("[data-icon]")
  .forEach((n) => (n.innerHTML = icon(n.dataset.icon)));
let toastTimer;
function toast(s) {
  $("toast").textContent = s;
  $("toast").hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => ($("toast").hidden = true), 3300);
}
async function api(path, body = {}, token = "") {
  if (window.YaoNative) return nativeAPI(path, body);
  const listRead =
    path === "cmd" &&
    [
      "watchQueue",
      "addLater",
      "findSeries",
      "previewBatch",
      "batchStep",
      "ranking",
      "updates",
      "popular",
      "recommend",
      "search",
      "folders",
      "favorites",
      "later",
      "history",
    ].includes(body?.Action);
  const r = await fetch("/" + path, {
    method: "POST",
    headers: {
      "X-Yao": "1",
      "Content-Type": "application/json",
      ...(token ? { Authorization: "Bearer " + token } : {}),
    },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(
      path === "unlockAction" ? 420000 : path === "startupToggle" ? 120000 : listRead ? 15500 : 9800,
    ),
  });
  if (!r.ok)
    throw Object.assign(Error((await r.text()).trim()), { code: r.status });
  return r.json();
}
function message(e) {
  return e.code
    ? e.message
    : "连接中断，请确认电脑端已开启，且手机仍在同一 Wi-Fi 下";
}

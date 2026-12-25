(() => {
  const ping = () => {
    try {
      chrome.runtime.sendMessage("ready").catch(() => {});
    } catch {}
  };
  if (globalThis.__yao) {
    ping();
    return;
  }
  globalThis.__yao = true;
  const lists = globalThis.yaoPlaylist;
  const bili = location.hostname === "www.bilibili.com";
  const video = () =>
    [...document.querySelectorAll("video")].sort(
      (a, b) => score(b) - score(a),
    )[0];
  function score(v) {
    return (
      v.clientWidth * v.clientHeight +
      (!v.paused ? 1000000 : 0) +
      (v.closest("#bilibili-player,.bpx-player-container") ? 2000000 : 0)
    );
  }
  const visible = (s) =>
    [...document.querySelectorAll(s)].find(
      (n) =>
        n.getClientRects().length &&
        n.getAttribute("aria-disabled") !== "true" &&
        !n.disabled &&
        !n.classList.contains("disabled"),
    );

  let end = null,
    wasFull = false,
    exitTime = -10000;
  document.addEventListener("fullscreenchange", () => {
    if (!document.fullscreenElement && wasFull) exitTime = performance.now();
    wasFull = !!document.fullscreenElement;
  });
  window.addEventListener(
    "ended",
    (event) => {
      const v = video();
      if (!bili || event.target !== v || !v.ended || !lists?.media()) return;
      end = {
        EndID: crypto.randomUUID(),
        EndMedia: lists.media(),
        EndFull: inFull(v) || wasFull || performance.now() - exitTime < 1200,
        at: performance.now(),
      };
      ping();
    },
    true,
  );
  function snapshot() {
    const v = video();
    if (!v) return null;
    const title =
      document.querySelector("h1.video-title")?.textContent.trim() ||
      document.title;
    return {
      ...(lists?.state(v) || {}),
      ExploreCap: !!(bili && globalThis.yaoAccount?.explore),
      FeedCap: !!(bili && globalThis.yaoAccount?.feeds),
      LibraryCap: !!(bili && globalThis.yaoAccount),
      ...(end && performance.now() - end.at < 5000 ? end : {}),
      Site: bili ? "哔哩哔哩" : location.hostname,
      Title: title.replace(/_哔哩哔哩.*$/, "").slice(0, 180),
      Time: v.currentTime || 0,
      Duration: Number.isFinite(v.duration) ? v.duration : 0,
      Rate: v.playbackRate,
      Paused: v.paused,
      Muted: v.muted,
      Volume: v.volume,
      Full: inFull(v),
      CanFull: true,
    };
  }
  function episode(v, dir) {
    if (!bili) throw Error("该网页不支持切集");
    const selector =
      dir > 0
        ? ".bpx-player-ctrl-next,.bilibili-player-video-btn-next"
        : ".bpx-player-ctrl-prev,.bilibili-player-video-btn-prev";
    const item = visible(
      "#multi_page .list-box li.on,.video-pod__item.active,.video-episode-card__info-playing,.video-pod__item.playing,.ep-list-wrapper .ep-item.active",
    );
    let sibling =
      dir > 0 ? item?.nextElementSibling : item?.previousElementSibling;
    if (sibling?.matches("li,.video-pod__item,.ep-item")) {
      (
        sibling.querySelector("a,.clickitem,.video-pod__item") || sibling
      ).click();
      return;
    }
    const btn = visible(selector);
    if (btn) {
      btn.click();
      return;
    }
    throw Error(
      dir > 0 ? "未找到下一集按钮" : "未找到上一集，请在电脑上检查分集列表",
    );
  }
  const inFull = (v) =>
    !!(document.fullscreenElement && document.fullscreenElement.contains(v));
  const foreground = () =>
    document.visibilityState === "visible" && document.hasFocus();
  let armed = null,
    failure = "";
  function cancelFull() {
    if (armed) clearTimeout(armed.timer);
    armed = null;
  }
  window.addEventListener("blur", cancelFull);
  document.addEventListener("visibilitychange", cancelFull);
  function prepareFull() {
    const v = video();
    if (!v) throw Error("尚未加载视频");
    if (inFull(v)) return {};
    if (document.fullscreenElement) throw Error("请先退出当前其他内容的全屏");
    if (!foreground())
      throw Error("请将电脑上的目标视频置于前台，点击视频后再试");
    if (!document.fullscreenEnabled) throw Error("此页面未获浏览器全屏权限");
    cancelFull();
    failure = "";
    armed = {
      v,
      until: performance.now() + 1300,
      timer: setTimeout(cancelFull, 1300),
    };
    return { ready: true };
  }
  window.addEventListener(
    "keydown",
    (e) => {
      if (
        !armed ||
        !e.isTrusted ||
        e.repeat ||
        (e.key !== "F24" && e.keyCode !== 135 && e.code !== "F24")
      )
        return;
      const { v, until } = armed;
      cancelFull();
      if (
        performance.now() > until ||
        !foreground() ||
        video() !== v ||
        document.fullscreenElement
      )
        return;
      e.preventDefault();
      e.stopImmediatePropagation();
      try {
        const box = v.closest(
          ".bpx-player-container,#bilibili-player,.bilibili-player-video-wrap",
        );
        const sel =
          ".bpx-player-ctrl-full,.bilibili-player-video-btn-fullscreen";
        const btn =
          bili && (box?.querySelector(sel) || document.querySelector(sel));
        if (
          btn &&
          !btn.disabled &&
          btn.getAttribute("aria-disabled") !== "true"
        ) {
          btn.click();
        } else {
          const root = (bili && box) || v;
          root.requestFullscreen().catch(() => {
            failure = "浏览器拒绝了全屏，请检查网站全屏权限";
          });
        }
      } catch {
        failure = "未能调用播放器全屏，请刷新电脑视频页";
      }
    },
    true,
  );
  async function confirmFull() {
    const end = performance.now() + 1250;
    while (!failure && performance.now() < end) {
      if (inFull(video())) {
        cancelFull();
        return;
      }
      await new Promise((done) => setTimeout(done, 45));
    }
    cancelFull();
    throw Error(
      failure || "未进入全屏，请点击电脑视频后重试，或检查 F24 是否被占用",
    );
  }
  let adjusted = false;
  for (const evt of ["pointerdown", "keydown"])
    document.addEventListener(
      evt,
      (e) => {
        if (e.isTrusted && e.code !== "F24") adjusted = true;
      },
      true,
    );
  async function command({
    Action: a,
    Value: n,
    Item,
    Source,
    Actor,
    NativeWatch,
    WatchOID,
  }) {
    if (
      a === "jump" &&
      Item &&
      Item !== Source &&
      lists?.media() === Item &&
      lists.onWatch() === !!NativeWatch
    )
      return { data: { opened: Item, full: !!document.fullscreenElement } };
    if (Source && lists?.media() !== Source)
      throw Error("电脑已换片，请刷新列表");
    const v = video();
    if (!v) throw Error("页面尚未加载视频");
    switch (a) {
      case "dropLater":
      case "addLater":
        if (!bili || !globalThis.yaoAccount?.addLater)
          throw Error("请刷新电脑 B 站视频页");
        return {
          data: await globalThis.yaoAccount.addLater(
            Item,
            Actor,
            a === "dropLater",
          ),
        };
      case "findSeries":
      case "reviewWatch":
      case "watchQueue":
      case "search":
      case "recommend":
      case "history":
      case "popular":
      case "updates":
      case "ranking":
      case "folders":
      case "favorites":
      case "later":
        if (!bili || !globalThis.yaoAccount)
          throw Error("请打开 B 站普通视频页");
        return { data: await globalThis.yaoAccount.read(a, Item, n) };
      case "jump": {
        if (
          !bili ||
          !lists ||
          !/^BV[a-zA-Z0-9]{10}:[1-9][0-9]{0,4}$/.test(Item)
        )
          throw Error("无效的选集");
        const full = inFull(v);
        adjusted = false;
        const native = lists.onWatch();
        if (NativeWatch && !globalThis.yaoAccount?.watchAddress)
          throw Error("请重新加载 3.1.5 扩展并刷新 B 站页面");
        if (native === !!NativeWatch && Item === lists.media()) {
          if (v.ended || v.duration - v.currentTime < 0.5) v.currentTime = 0;
        } else if (NativeWatch) {
          const url = await globalThis.yaoAccount.watchAddress(Item, WatchOID);
          if (lists.media() !== (Source || ""))
            throw Error("视频已切换，请重试");
          lists.openWatch(Item, Source || "", url, v);
        } else if (native) {
          // Even the same BV must leave the native list for temporary play.
          // Otherwise both dispatchers could respond to the same ended event.
          lists.leaveWatch(Item, Source || "");
        } else {
          setTimeout(() => lists.advance(Item, Source || "", video), 150);
        }
        return { data: { full, opened: Item } };
      }
      case "position": {
        if (!bili || !Source || lists?.media() !== Source || adjusted) break;
        if (
          !Number.isFinite(v.duration) ||
          !Number.isInteger(n) ||
          n < 0 ||
          n >= v.duration
        )
          throw Error("进度与当前视频不符，已跳过定位");
        if (n === 0 || Math.abs(v.currentTime - n) > 2) v.currentTime = n;
        break;
      }
      case "playlist":
        if (!lists) throw Error("仅支持 B 站普通视频页");
        return { data: await lists.list() };
      case "pick":
        if (!lists) throw Error("请刷新 B 站视频页");
        return { data: lists.pick(Item, Source, inFull(v)) };
      case "play":
        if (v.paused) await v.play();
        break;
      case "toggle":
        if (v.paused) await v.play();
        else v.pause();
        break;
      case "mute":
        v.muted = !v.muted;
        break;
      case "volume":
        v.volume = n;
        v.muted = n === 0;
        break;
      case "rate":
        v.playbackRate = n;
        break;
      case "skip":
      case "seek":
        adjusted = true;
        if (!Number.isFinite(v.duration)) throw Error("当前视频无法调整进度");
        v.currentTime = Math.max(
          0,
          Math.min(v.duration, a === "skip" ? v.currentTime + n : n),
        );
        break;
      case "fullscreen":
        if (n === 1) return prepareFull();
        cancelFull();
        if (inFull(v)) await document.exitFullscreen();
        if (inFull(v)) throw Error("退出全屏未完成，请按 Esc");
        break;
      case "confirmFull":
        await confirmFull();
        break;
      case "cancelFull":
        cancelFull();
        break;
      case "danmu": {
        if (!bili) throw Error("仅支持 B 站");
        const btn = visible(
          ".bpx-player-dm-switch input,.bpx-player-dm-switch .bui-switch,.bpx-player-dm-switch,.bilibili-player-video-danmaku-switch",
        );
        const input = document.querySelector(
          ".bpx-player-dm-switch input[type=checkbox]",
        );
        if (!(input || btn)) throw Error("未找到弹幕开关");
        (input || btn).click();
        break;
      }
      case "prev":
      case "next":
        if (NativeWatch && !lists?.onWatch())
          throw Error("电脑已退出稍后再看，请刷新");
        if (lists?.onWatch()) {
          lists.watchStep(a, v);
          break;
        }
        if (lists) {
          const change = await lists.step(a === "next" ? 1 : -1, inFull(v));
          if (change) return { data: change };
        }
        episode(v, a === "next" ? 1 : -1);
        break;
      default:
        throw Error("不支持的操作");
    }
  }
  chrome.runtime.onMessage.addListener((m, s, reply) => {
    if (m.Action === "read") {
      reply(snapshot());
      return;
    }
    command(m)
      .then((result) => reply(result || {}))
      .catch((e) =>
        reply({
          error:
            e.name === "NotAllowedError"
              ? "浏览器阻止了有声播放，请检查 B 站自动播放权限。"
              : e.message,
        }),
      );
    return true;
  });
  ping();
  setInterval(ping, 12000);
  document.addEventListener("visibilitychange", ping);
  document.addEventListener("play", ping, true);
})();

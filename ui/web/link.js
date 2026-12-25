const transfer = (() => {
  const pc = document.body.classList.contains("desktop");
  let token = "",
    peer = "",
    cfg = {},
    devices = [],
    stamp = "",
    listKey = "",
    draft = null,
    loading = false,
    upload = null,
    serial = 0,
    refreshAdmin;
  const node = (tag, t) => {
    const b = document.createElement(tag);
    b.textContent = t;
    return b;
  };
  const size = (n) =>
    n >= 1073741824
      ? (n / 1073741824).toFixed(2) + " GiB"
      : n >= 1048576
        ? (n / 1048576).toFixed(1) + " MiB"
        : n >= 1024
          ? Math.ceil(n / 1024) + " KiB"
          : n + " B";
  const path = (s, id = "") =>
    "link/" +
    s +
    "?peer=" +
    encodeURIComponent(peer) +
    "&id=" +
    encodeURIComponent(id);
  const notes = { files: "", clips: "" };
  let sending = "";
  function showNote() {
    $("sendInfo").textContent =
      sending && sending !== channel
        ? sending === "files"
          ? "文件传输中，完成后可发送剪贴板内容"
          : "剪贴板发送中，请稍候"
        : notes[channel];
    $("resumeSend").hidden = $("dismissSend").hidden =
      channel !== "files" || !again;
    $("progRow").hidden = !sending || channel !== sending;
  }
  const status = (s) => {
    notes[sending || channel] = s;
    showNote();
  };
  const btn = (t, fn) => {
    const b = node("button", t);
    b.onclick = async () => {
      b.disabled = true;
      try {
        await fn();
      } catch (e) {
        toast(e.message);
      } finally {
        b.disabled = false;
      }
    };
    return b;
  };
  let channel = "files",
    canFile = false,
    canClip = false;
  function channelView(type) {
    if (channel !== type) $("parcels").replaceChildren();
    channel = type;
    showNote();
    const clips = channel === "clips";
    $("fileBlock").hidden = !canFile || clips;
    $("clipBlock").hidden = !canClip || !clips;
    $("handoff").hidden = clips ? !canClip : !canFile;
    if (pc) {
      $("directory").hidden = clips;
      for (const b of document.querySelectorAll("[data-channel]"))
        b.setAttribute("aria-pressed", String(b.dataset.channel === channel));
    } else {
      $("transferTitle").textContent = clips ? "剪贴板" : "文件传输";
      $("recordTime").textContent = clips ? "保留 30 分钟" : "记录保留 24 小时";
      $("transferHint").hidden = clips;
    }
    const title = clips ? "剪贴板" : "文件";
    $("grantInfo").textContent = !peer
      ? pc && devices.length
        ? "请选择收到文件的连接，并核对手机连接设置里的编号。"
        : "手机配对后选择设备并授权。"
      : $("handoff").hidden
        ? pc
          ? "先开启" + title + "互传，再为这台手机勾选「" + title + "」。"
          : "请在电脑的「文件互传」中开启" +
            title +
            "互传，并为 " +
            (window.YaoNative ? "App" : "Web") +
            " · " +
            peer.slice(-4).toUpperCase() +
            " 勾选「" +
            title +
            "」。"
        : (pc
            ? "只发给选中的连接，App 和 Web 分别授权。"
            : (window.YaoNative ? "App" : "Web") +
              " · " +
              peer.slice(-4).toUpperCase()) +
          (clips ? "  仅手动发送时共享。" : "");
    listKey = "";
    refresh();
  }
  if (pc)
    for (const b of document.querySelectorAll("[data-channel]"))
      b.onclick = () => channelView(b.dataset.channel);
  function hide() {
    if (pc) return;
    $("exchange").hidden = true;
    $("xTab").setAttribute("aria-pressed", "false");
    $("mediaTab").setAttribute("aria-pressed", "true");
  }
  function image(f) {
    if (
      f &&
      (f.size > 12 * 1024 * 1024 ||
        !/^image\/(png|jpeg|webp|gif)$/.test(f.type))
    ) {
      toast("图片请使用 12 MB 内的 PNG、JPG、WebP 或 GIF");
      return;
    }
    if (draft) URL.revokeObjectURL($("draftImage").src);
    draft = f;
    $("preview").hidden = !f;
    $("draftImage").removeAttribute("src");
    if (f) $("draftImage").src = URL.createObjectURL(f);
    $("draft").disabled = !!f;
    $("sendClip").textContent = f ? "发送图片" : "发送";
  }
  function reset() {
    serial++;
    stamp = listKey = peer = token = "";
    upload?.abort();
    upload = null;
    retryUI(null);
    image(null);
    $("draft").value = "";
    $("parcels").replaceChildren();
    sending = notes.files = notes.clips = "";
    showNote();
    $("fileCode")?.close();
  }
  function sync(id, dev, auth) {
    const files = !!(dev?.Files && cfg.Files),
      clip = !!(dev?.Clipboard && cfg.Clipboard);
    const st = JSON.stringify([
      id,
      files,
      clip,
      !!cfg.Files,
      !!cfg.Clipboard,
      pc && !!devices.length,
    ]);
    if (st === stamp) return;
    const visible = !$("exchange").hidden;
    reset();
    stamp = st;
    peer = id;
    token = auth;
    if (pc) {
      $("pcChoice").hidden = !devices.length || !(cfg.Files || cfg.Clipboard);
      $("gFiles").checked = files;
      $("gClip").checked = clip;
      $("gFiles").disabled = !dev || !cfg.Files;
      $("gClip").disabled = !dev || !cfg.Clipboard;
    } else {
      $("exchange").hidden = !visible;
    }
    canFile = files;
    canClip = clip;
    channelView(channel);
    $("readClip").hidden = !window.YaoNative && !navigator.clipboard?.readText;
    if (pc && !(cfg.Files || cfg.Clipboard))
      $("grantInfo").textContent =
        "按需开启文件或剪贴板互传，然后选择已配对的手机并授权。无需安装浏览器扩展。";
    refresh();
  }
  function desktop(d, cb) {
    cfg = d.features;
    devices = d.devices;
    refreshAdmin = cb;
    $("exchange").hidden = false;
    $("refreshBox").hidden = !(cfg.Files || cfg.Clipboard);
    const pick = $("peer"),
      options = JSON.stringify(devices.map((x) => [x.ID, x.IP, x.App]));
    if (pick.dataset.ids !== options) {
      const prev = pick.value;
      const previousStillHere = devices.some((x) => x.ID === prev);
      if (prev && !previousStillHere) pick.dataset.reselect = "yes";
      const choose =
        !previousStillHere && (devices.length > 1 || pick.dataset.reselect);
      pick.dataset.ids = options;
      pick.replaceChildren(
        ...devices.map(
          (x) =>
            new Option(
              (x.App ? "App · 加密" : "Web · 临时") +
                "  /  " +
                x.IP +
                "  /  " +
                x.ID.slice(-4).toUpperCase(),
              x.ID,
            ),
        ),
      );
      if (choose && devices.length) {
        const hint = new Option("请选择 App 或 Web 连接", "");
        hint.disabled = true;
        pick.prepend(hint);
        pick.value = "";
      } else if (previousStillHere) pick.value = prev;
    }
    sync(
      pick.value,
      devices.find((x) => x.ID === pick.value),
      "",
    );
  }
  function show(type) {
    channelView(type);
    $("exchange").hidden = false;
    $("mediaView").hidden = true;
    $("xTab").setAttribute("aria-pressed", "true");
    $("mediaTab").setAttribute("aria-pressed", "false");
    window.scrollTo(0, 0);
    refresh();
  }
  if (pc) {
    $("peer").onchange = () => {
      delete $("peer").dataset.reselect;
      sync(
        $("peer").value,
        devices.find((x) => x.ID === $("peer").value),
        "",
      );
    };
    for (const id of ["gFiles", "gClip"])
      $(id).onchange = async () => {
        if (
          !$(id).checked &&
          !confirm("撤销授权会清除该设备对应的暂存内容。确认撤销？")
        ) {
          $(id).checked = true;
          return;
        }
        const current = peer;
        try {
          const d = await api(path("grant"), {
            Files: $("gFiles").checked,
            Clipboard: $("gClip").checked,
          });
          if (current === peer) {
            Object.assign(devices.find((x) => x.ID === peer) || {}, d);
            sync(peer, d, "");
          }
        } catch (e) {
          toast(message(e));
          stamp = "";
        }
        refreshAdmin();
      };
    $("hideCode").onclick = () => $("fileCode").close();
  }
  async function refresh() {
    if (
      !peer ||
      loading ||
      $("exchange").hidden ||
      $("handoff").hidden ||
      document.hidden
    )
      return;
    const v = serial;
    loading = true;
    try {
      const all = await api(path("list"), {}, token);
      const entries = all.filter((r) =>
        channel === "files" ? r.Kind === "file" : r.Kind !== "file",
      );
      if (v !== serial) return;
      const mark =
        entries.map((r) => r.ID + ":" + r.Count + ":" + r.Size).join() ||
        "empty";
      if (mark === listKey) return true;
      listKey = mark;
      const box = $("parcels");
      box.replaceChildren();
      if (!entries.length) box.append(node("small", "还没有收发内容"));
      for (const row of entries.reverse()) box.append(card(row));
      return true;
    } catch (e) {
      if (v === serial && [401, 403].includes(e.code)) reset();
      return false;
    } finally {
      loading = false;
    }
  }
  $("refreshBox").onclick = () => {
    listKey = "";
    refresh();
  };
  setInterval(refresh, 2200);
  async function binary(row, ticket = "") {
    const resp = await fetch("/" + path(ticket ? "take" : "get", row?.ID), {
      method: "POST",
      headers: {
        "X-Yao": "1",
        ...(token ? { Authorization: "Bearer " + token } : {}),
        ...(ticket ? { "X-Ticket": ticket } : {}),
      },
      body: "{}",
    });
    if (!resp.ok) throw Error(await resp.text());
    return {
      blob: await resp.blob(),
      name: decodeURIComponent(resp.headers.get("X-Name") || "YaoLink.bin"),
    };
  }
  function save({ blob, name }) {
    const a = node("a", "");
    a.download = name;
    a.href = URL.createObjectURL(blob);
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 60000);
  }
  async function copyText(area) {
    if (window.YaoNative) {
      YaoNative.copyText(area.value);
      toast("已复制");
      return;
    }
    try {
      await navigator.clipboard.writeText(area.value);
    } catch {
      area.focus();
      area.select();
      area.setSelectionRange(0, area.value.length);
      if (!document.execCommand("copy")) {
        toast("已选中文字，请长按复制");
        return;
      }
    }
    toast("已复制");
  }
  async function copyImage(row) {
    const { blob } = await binary(row);
    const bitmap = await createImageBitmap(blob);
    if (bitmap.width * bitmap.height > 24000000) {
      bitmap.close();
      throw Error("图片较大，请下载保存");
    }
    const c = document.createElement("canvas");
    c.width = bitmap.width;
    c.height = bitmap.height;
    c.getContext("2d").drawImage(bitmap, 0, 0);
    bitmap.close();
    const png = await new Promise((resolve) => c.toBlob(resolve, "image/png"));
    await navigator.clipboard.write([new ClipboardItem({ "image/png": png })]);
    toast("已复制图片");
  }
  function card(r) {
    const box = node("article", ""),
      actions = node("div", "");
    actions.className = "actions";
    box.append(
      node(
        "small",
        (r.FromPC === pc ? "已发送" : "已收到") +
          " · " +
          (r.Kind === "text" ? "文本" : r.Kind === "image" ? "图片" : "文件") +
          " · " +
          size(r.Size) +
          " · " +
          new Date((r.Created || r.Until - 1800) * 1000).toLocaleTimeString(),
      ),
    );
    if (r.Kind === "text") {
      const area = node("textarea", "");
      area.value = r.Note;
      area.readOnly = true;
      box.append(area);
      actions.append(btn("复制", () => copyText(area)));
    } else {
      box.append(node("strong", r.Name));
      if (r.Mode)
        box.append(
          node(
            "small",
            { saved: "已保存到电脑", direct: "原件直传", cache: "网页暂存" }[
              r.Mode
            ] + (r.Count ? " · " + r.Count + " 个文件 · ZIP" : ""),
          ),
        );
      if (pc && r.Mode === "saved")
        actions.append(btn("打开目录", () => api(path("location", r.ID))));
      if (r.Count < r.Expected)
        box.append(node("small", "正在暂存 · " + r.Count + "/" + r.Expected));
      else if (r.Kind === "file")
        actions.append(
          btn(r.Count ? "下载 ZIP" : "下载", async () =>
            window.YaoNative
              ? nativeDownload(await api(path("url", r.ID), {}, token), r.Name)
              : startDownload(await api(path("url", r.ID), {}, token)),
          ),
        );
      else
        actions.append(
          btn("下载", async () =>
            window.YaoNative
              ? nativeDownload(path("get", r.ID), r.Name)
              : save(await binary(r)),
          ),
        );
      if (
        !window.YaoNative &&
        r.Kind === "image" &&
        navigator.clipboard?.write &&
        window.ClipboardItem
      )
        actions.append(btn("复制图片", () => copyImage(r)));
      if (pc && r.FromPC && r.Kind === "file" && r.Count >= r.Expected)
        actions.append(
          btn("下载码", async () => {
            const code = await api(path("qr", r.ID));
            $("oneQR").src = code;
            $("fileCode").showModal();
          }),
        );
    }
    actions.append(
      btn("移除", async () => {
        if (
          confirm(
            "从双方移除这条分享？暂存内容会清除，电脑原件和已保存的文件会保留。",
          )
        ) {
          await api(path("delete", r.ID), {}, token);
          await refresh();
        }
      }),
    );
    box.append(actions);
    return box;
  }
  function sendOne(b, kind) {
    if (window.YaoNative) {
      const ctrl = new AbortController();
      upload = ctrl;
      return nativeUpload(
        path("send") + "&kind=" + kind,
        b,
        { "X-Name": encodeURIComponent(b.name || "clip") },
        ctrl.signal,
        (n) => ($("prog").value = (100 * n) / b.size),
      );
    }
    return new Promise((resolve, reject) => {
      const x = new XMLHttpRequest();
      upload = x;
      x.open("POST", "/" + path("send") + "&kind=" + kind);
      x.setRequestHeader("X-Yao", "1");
      if (token) x.setRequestHeader("Authorization", "Bearer " + token);
      if (b.name) x.setRequestHeader("X-Name", encodeURIComponent(b.name));
      x.upload.onprogress = (e) => {
        $("prog").value = e.total ? (e.loaded * 100) / e.total : 0;
      };
      x.onload = () =>
        x.status === 200
          ? resolve()
          : reject(Error(x.responseText || "传输失败"));
      x.onerror = () => reject(Error("连接中断，传输失败"));
      x.onabort = () => reject(Error("已取消"));
      x.send(b);
    });
  }
  const chunkSize = 8 * 1024 * 1024;
  const randomID = () =>
    Array.from(crypto.getRandomValues(new Uint8Array(24)), (v) =>
      v.toString(16).padStart(2, "0"),
    ).join("");
  let again = null,
    paused = false;
  function retryUI(job) {
    again = job;
    showNote();
  }
  $("resumeSend").onclick = () => {
    if (again && !upload) send(again.files, "file");
  };
  $("dismissSend").onclick = () => {
    retryUI(null);
    status("已收起。重新选择同一文件可尝试续传。");
  };
  async function uploadFile(entry, index, count, v) {
    const file = entry.file || entry;
    const rel = entry.rel || "";
    const id =
      "YaoLink.transfer:" +
      JSON.stringify([pc, rel, file.name, file.size, file.lastModified]);
    let key = localStorage.getItem(id);
    if (!key) {
      key = randomID();
      localStorage.setItem(id, key);
    }
    const group = entry.group || "";
    const ctrl = new AbortController();
    upload = ctrl;
    const pieces = [];
    for (const offset of [
      0,
      Math.floor(file.size / 2),
      Math.max(0, file.size - 128),
    ]) {
      const buf = await file.slice(offset, offset + 128).arrayBuffer();
      pieces.push(btoa(String.fromCharCode(...new Uint8Array(buf))));
    }
    const headers = {
      "X-Yao": "1",
      "X-Resume": key,
      "X-Size": String(file.size),
      "X-Stamp": file.lastModified + "-" + pieces.join("-"),
      "X-Name": encodeURIComponent(file.name),
      "X-Relative": encodeURIComponent(rel),
      "X-Group": group,
      "X-Count": String(entry.expected || 0),
      ...(token ? { Authorization: "Bearer " + token } : {}),
    };
    function check() {
      if (v !== serial || paused) throw Error("已暂停");
    }
    const show = (pos) => {
      if (v !== serial) return;
      const percent = file.size ? Math.min(100, (pos * 100) / file.size) : 100;
      $("prog").value = percent;
      status(
        index +
          1 +
          "/" +
          count +
          " · " +
          file.name +
          " · " +
          percent.toFixed(1) +
          "% · " +
          size(pos) +
          " / " +
          size(file.size),
      );
    };
    check();
    let offset, done;
    if (window.YaoNative) {
      ({ offset, done } = await invoke(
        path("offset"),
        "{}",
        headers,
        false,
        "",
        ctrl.signal,
      ));
    } else {
      const response = await fetch("/" + path("offset"), {
        method: "POST",
        headers,
        body: "{}",
        signal: ctrl.signal,
      });
      if (!response.ok) throw Error((await response.text()).trim());
      ({ offset, done } = await response.json());
    }
    check();
    show(offset);
    while (!done) {
      check();
      const part = file.slice(offset, offset + chunkSize);
      const result = window.YaoNative
        ? await nativeUpload(
            path("chunk"),
            part,
            { ...headers, "X-Offset": String(offset) },
            ctrl.signal,
            (n) => show(offset + n),
          )
        : await new Promise((resolve, reject) => {
            const x = new XMLHttpRequest();
            upload = x;
            x.open("POST", "/" + path("chunk"));
            for (const [k, val] of Object.entries(headers))
              x.setRequestHeader(k, val);
            x.setRequestHeader("X-Offset", String(offset));
            x.upload.onprogress = (e) => show(offset + e.loaded);
            x.onload = () => {
              if (x.status !== 200) {
                reject(Error(x.responseText.trim() || "上传失败"));
                return;
              }
              try {
                resolve(JSON.parse(x.responseText));
              } catch {
                reject(Error("无法确认进度"));
              }
            };
            x.onerror = () => reject(Error("网络中断"));
            x.onabort = () => reject(Error("已暂停"));
            x.send(part);
          });
      if (result.offset !== offset + part.size || (!part.size && !result.done))
        throw Error("断点不一致，请重试");
      offset = result.offset;
      done = result.done;
      show(offset);
    }
    localStorage.removeItem(id);
  }
  async function send(files, kind) {
    if (sending) {
      toast("请先完成当前发送任务");
      return;
    }
    if (!files.length || !peer) return;
    if (
      again &&
      files !== again.files &&
      kind === "file" &&
      !confirm("当前暂停的任务仍可通过重选原文件恢复。切换任务？")
    )
      return;
    if (kind === "file") retryUI(null);
    const v = serial;
    paused = false;
    sending = kind === "file" ? "files" : "clips";
    showNote();
    $("prog").value = 0;
    $("stopSend").textContent = kind === "file" ? "暂停" : "取消";
    let n = 0;
    try {
      for (const f of files) {
        if (v !== serial) return;
        if (kind === "file") await uploadFile(f, n, files.length, v);
        else {
          if (kind === "text" && f.size > 16384)
            throw Error("文字超过 16 KB，请改用文件");
          status("发送剪贴板…");
          await sendOne(f, kind);
        }
        n++;
      }
      if (v === serial) {
        status(
          "已发送 " +
            n +
            " 项" +
            (!pc && kind === "file" ? "，已保存到电脑" : ""),
        );
        if (kind === "image") image(null);
        if (kind === "text") $("draft").value = "";
        await refresh();
      }
    } catch (e) {
      if (v === serial) {
        status(
          (paused ? "已暂停" : e.message) +
            (kind === "file" ? " · 可从已保存的分块继续" : ""),
        );
        if (kind === "file") retryUI({ files: files.slice(n) });
      }
    } finally {
      if (v === serial) {
        upload = null;
        sending = "";
        showNote();
      }
    }
  }
  $("stopSend").onclick = () => {
    paused = true;
    upload?.abort();
    upload = null;
  };
  const drop = $("drop");
  drop.onclick = () => $("files").click();
  $("files").onchange = (e) => {
    send([...e.target.files], "file");
    e.target.value = "";
  };
  async function selected(list) {
    if (!list.length) {
      toast("未找到文件，空目录请使用原生拖放");
      return;
    }
    const groups = new Map();
    for (const x of list) {
      if (x.rel) {
        const top = x.rel.split("/")[0];
        if (!groups.has(top)) groups.set(top, randomID());
        x.group = groups.get(top);
      }
    }
    const counts = new Map();
    for (const x of list)
      if (x.group) counts.set(x.group, (counts.get(x.group) || 0) + 1);
    for (const x of list) if (x.group) x.expected = counts.get(x.group);
    send(list, "file");
  }
  async function walk(entry, base, list) {
    if (list.length >= 20000) throw Error("网页拖放最多 20000 个文件");
    if (entry.isFile) {
      const file = await new Promise((ok, fail) => entry.file(ok, fail));
      list.push({ file, rel: base ? base + file.name : "" });
      return;
    }
    if (!pc) throw Error("手机请多选文件");
    const reader = entry.createReader();
    for (;;) {
      const entries = await new Promise((ok, fail) =>
        reader.readEntries(ok, fail),
      );
      if (!entries.length) break;
      for (const child of entries)
        await walk(child, base + entry.name + "/", list);
    }
  }
  drop.ondragover = (e) => {
    e.preventDefault();
    drop.classList.add("over");
  };
  drop.ondragleave = () => drop.classList.remove("over");
  drop.ondrop = async (e) => {
    e.preventDefault();
    drop.classList.remove("over");
    const v = serial;
    const entries = Array.from(e.dataTransfer.items || [], (i) =>
      i.webkitGetAsEntry?.(),
    ).filter(Boolean);
    if (!entries.length) {
      send([...e.dataTransfer.files], "file");
      return;
    }
    const list = [];
    try {
      status("正在读取文件列表…");
      for (const entry of entries) await walk(entry, "", list);
      if (v === serial) await selected(list);
    } catch (e) {
      status("文件夹读取失败：" + e.message);
    }
  };
  const startDownload = (url) => {
    if (!/^\/fetch\/[0-9a-f]{48}$/.test(url)) throw Error("无效的下载授权");
    const a = node("a", "");
    a.href = url;
    a.download = "";
    document.body.append(a);
    a.click();
    a.remove();
  };
  if (pc) {
    const storage = async (action, body = {}) => {
      const r = await fetch("/storage/" + action, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Yao": "1" },
        body: JSON.stringify(body),
      });
      if (!r.ok) throw Error((await r.text()).trim());
      return r.json();
    };
    const bind = (id, action, body, cb) => {
      const run = async () => {
        const label = $(id).textContent;
        $(id).disabled = true;
        if (action === "browse") $(id).textContent = "请选择目录";
        if (action === "drop") $(id).textContent = "等待拖入文件或关闭窗口";
        try {
          const result = await storage(action, body());
          cb(result);
        } catch (e) {
          toast(e.message);
        } finally {
          if (action === "browse" || action === "drop")
            $(id).textContent = label;
          $(id).disabled = false;
        }
      };
      $(id).onclick = run;
    };
    storage("dir")
      .then((path) => ($("saveDir").value = path))
      .catch((e) => toast(e.message));
    bind(
      "browseDir",
      "browse",
      () => ({}),
      (dir) => {
        $("saveDir").value = dir;
        toast("点击保存路径后生效");
      },
    );
    bind(
      "saveFolder",
      "save",
      () => ({ Dir: $("saveDir").value }),
      (dir) => {
        $("saveDir").value = dir;
        toast("接收目录已保存");
      },
    );
    bind(
      "openDir",
      "open",
      () => ({}),
      () => {},
    );
    const published = (n) => {
      status("已直传分享 " + n + " 项，下载期间请保留原文件");
      refresh();
    };
    bind("nativeDrop", "drop", () => ({ ID: peer }), published);
    bind(
      "publish",
      "share",
      () => ({ ID: peer, Path: $("directPath").value }),
      (n) => {
        published(n);
        $("directPath").value = "";
      },
    );
    $("folderPick").onclick = () => $("pickTree").click();
    $("pickTree").onchange = (e) => {
      selected(
        Array.from(e.target.files, (file) => ({
          file,
          rel: file.webkitRelativePath,
        })),
      );
      e.target.value = "";
    };
  }
  $("addPicture").onclick = () => $("imagePicker").click();
  $("imagePicker").onchange = (e) => {
    image(e.target.files[0]);
    e.target.value = "";
  };
  $("clearImage").onclick = () => image(null);
  $("draft").onpaste = (e) => {
    const f = e.clipboardData.files[0];
    if (f) {
      e.preventDefault();
      image(f);
    }
  };
  $("readClip").onclick = async () => {
    if (window.YaoNative) {
      image(null);
      YaoNative.pasteText();
      return;
    }
    const v = serial;
    try {
      if (navigator.clipboard.read) {
        const entry = (await navigator.clipboard.read())[0];
        if (v !== serial) return;
        if (entry?.types.includes("image/png")) {
          const b = await entry.getType("image/png");
          if (v === serial)
            image(new File([b], "clipboard.png", { type: "image/png" }));
          return;
        }
      }
      const value = await navigator.clipboard.readText();
      if (v === serial) {
        image(null);
        $("draft").value = value;
      }
    } catch {
      toast("请直接在输入框内粘贴");
    }
  };
  $("sendClip").onclick = () => {
    if (draft) send([draft], "image");
    else if ($("draft").value) send([new Blob([$("draft").value])], "text");
    else toast("请先粘贴内容或选择图片");
  };
  function checkCode(hash) {
    if (pc || !/^file=[a-f0-9]{48}$/.test(hash)) return;
    const ticket = hash.slice(5);
    $("grab").showModal();
    $("declineFile").onclick = () => $("grab").close();
    $("acceptFile").onclick = async () => {
      $("acceptFile").disabled = true;
      try {
        const r = await fetch("/link/claim", {
          method: "POST",
          headers: { "X-Yao": "1", "X-Ticket": ticket },
          body: "{}",
        });
        if (!r.ok) throw Error((await r.text()).trim());
        startDownload(await r.json());
      } catch (e) {
        toast(e.message);
      } finally {
        $("acceptFile").disabled = false;
        $("grab").close();
      }
    };
  }
  checkCode(location.hash.slice(1));
  return {
    sendingFile: () => sending === "files",
    desktop,
    show,
    refresh,
    hide,
    reset,
    checkCode,
    mobile: (d, t) => {
      cfg = d.features;
      sync(d.self.ID, d.self, t);
    },
  };
})();

// Return only public playlist fields. The page script has no extension privileges.
(() => {
  const page = (p) => ({
    page: p.page,
    cid: p.cid,
    part: p.part,
    duration: p.duration,
    first_frame: p.first_frame,
  });
  document.addEventListener("yao:read-list", () => {
    try {
      const d = window.__INITIAL_STATE__?.videoData;
      if (!d?.bvid) return;
      const s = d.ugc_season;
      const info = {
        bvid: d.bvid,
        pic: d.pic,
        pages: d.pages?.map(page),
        ugc_season: s && {
          title: s.title,
          cover: s.cover,
          sections: s.sections?.map((sec) => ({
            title: sec.title,
            episodes: sec.episodes?.map((e) => ({
              bvid: e.bvid,
              title: e.title,
              page: e.page && page(e.page),
              arc: {
                pic: e.arc?.pic,
                duration: e.arc?.duration,
                title: e.arc?.title,
              },
            })),
          })),
        },
      };
      document.dispatchEvent(
        new CustomEvent("yao:public-list", { detail: JSON.stringify(info) }),
      );
    } catch {}
  });
})();

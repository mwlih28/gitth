// Kaptan panel — vanilla ES modules, derleme adımı yok.
import { h, el, fmtBytes, fmtRate, fmtUptime, clamp, escapeHtml } from "./util.js";
import { AreaChart } from "./chart.js";

/* ---------------- API katmanı ---------------- */
const api = {
  async req(method, path, body, isForm) {
    const opts = { method, headers: {} };
    if (method !== "GET") opts.headers["X-Kaptan"] = "1";
    if (body !== undefined) {
      if (isForm) opts.body = body;
      else { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
    }
    const res = await fetch("/api" + path, opts);
    if (res.status === 401) { showLogin(); throw new Error("oturum gerekli"); }
    const ct = res.headers.get("content-type") || "";
    const data = ct.includes("json") ? await res.json() : await res.text();
    if (!res.ok) throw new Error((data && data.error) || res.statusText);
    return data;
  },
  get: (p) => api.req("GET", p),
  post: (p, b) => api.req("POST", p, b),
  form: (p, b) => api.req("POST", p, b, true),
};

/* ---------------- Toast bildirimleri ---------------- */
function toast(msg, kind = "") {
  const t = el("div", { class: "toast " + kind }, msg);
  document.getElementById("toasts").appendChild(t);
  setTimeout(() => { t.style.opacity = "0"; setTimeout(() => t.remove(), 200); }, 3200);
}
const ok = (m) => toast(m, "ok");
const err = (m) => toast(m, "err");

/* ---------------- Basit modal ---------------- */
function modal({ title, desc, body, confirmText = "Tamam", danger, onConfirm }) {
  return new Promise((resolve) => {
    const back = el("div", { class: "modal-back" });
    const box = el("div", { class: "modal" });
    box.appendChild(el("h2", {}, title));
    if (desc) box.appendChild(el("p", {}, desc));
    if (body) box.appendChild(body);
    const cancel = el("button", { class: "btn" }, "Vazgeç");
    const confirm = el("button", { class: "btn " + (danger ? "btn-danger" : "btn-primary") }, confirmText);
    box.appendChild(el("div", { class: "modal-actions" }, [cancel, confirm]));
    back.appendChild(box);
    document.body.appendChild(back);
    const close = (v) => { back.remove(); resolve(v); };
    cancel.onclick = () => close(null);
    back.onclick = (e) => { if (e.target === back) close(null); };
    confirm.onclick = async () => {
      confirm.disabled = true;
      try { const r = onConfirm ? await onConfirm() : true; close(r); }
      catch (e) { err(e.message); confirm.disabled = false; }
    };
    document.addEventListener("keydown", function esc(e) {
      if (e.key === "Escape") { close(null); document.removeEventListener("keydown", esc); }
    });
  });
}
async function confirmDanger(title, desc, confirmText = "Sil") {
  return await modal({ title, desc, danger: true, confirmText, onConfirm: () => true });
}

/* ---------------- Görünüm yönetimi ---------------- */
const VIEWS = [
  { id: "dashboard", label: "Panel", ico: "▤", render: renderDashboard },
  { id: "processes", label: "Süreçler", ico: "⚙", render: renderProcesses },
  { id: "files", label: "Dosyalar", ico: "▦", render: renderFiles },
  { id: "docker", label: "Docker", ico: "▧", render: renderDocker },
  { id: "services", label: "Servisler", ico: "◈", render: renderServices },
  { id: "terminal", label: "Terminal", ico: "❯", render: renderTerminal },
  { id: "cron", label: "Zamanlanmış", ico: "◷", render: renderCron },
  { id: "settings", label: "Ayarlar", ico: "⚑", render: renderSettings },
];

let current = null;      // etkin görünüm id
let cleanup = null;      // görünümden çıkarken çağrılacak temizleyici
const viewEl = () => document.getElementById("view");

async function navigate(id) {
  if (cleanup) { try { cleanup(); } catch {} cleanup = null; }
  current = id;
  location.hash = id;
  const v = VIEWS.find((x) => x.id === id) || VIEWS[0];
  document.getElementById("view-title").textContent = v.label;
  for (const b of document.querySelectorAll("#nav button"))
    b.classList.toggle("active", b.dataset.id === v.id);
  document.getElementById("app").classList.remove("nav-open");
  viewEl().innerHTML = "";
  viewEl().appendChild(el("div", { class: "loading" }, "Yükleniyor…"));
  try {
    cleanup = (await v.render(viewEl())) || null;
  } catch (e) {
    viewEl().innerHTML = "";
    viewEl().appendChild(el("div", { class: "empty" }, "Hata: " + e.message));
  }
}

/* ================= PANEL (Dashboard) ================= */
async function renderDashboard(root) {
  root.innerHTML = "";
  const host = state.host || {};

  const stat = (label, id, sub) =>
    el("div", { class: "card stat" }, [
      el("span", { class: "label" }, label),
      el("span", { class: "value", id: "st-" + id }, "—"),
      el("div", { class: "meter", id: "mt-" + id }, el("span", {})),
      el("span", { class: "sub", id: "sub-" + id }, sub || ""),
    ]);

  const stats = el("div", { class: "grid cols-4" }, [
    stat("CPU kullanımı", "cpu"),
    stat("Bellek", "mem"),
    stat("Swap", "swap"),
    stat("Yük ortalaması", "load"),
  ]);

  const cpuChart = new AreaChart({ series: ["CPU %"], colors: ["--blue"], max: 100, unit: "%" });
  const netChart = new AreaChart({ series: ["İndirme", "Yükleme"], colors: ["--aqua", "--violet"], rate: true });

  const charts = el("div", { class: "grid cols-2" }, [
    el("div", { class: "card" }, [
      el("div", { class: "card-head" }, [el("h3", {}, "CPU geçmişi"), el("span", { class: "sub-note", id: "cpu-now" }, "")]),
      cpuChart.node,
    ]),
    el("div", { class: "card" }, [
      el("div", { class: "card-head" }, [el("h3", {}, "Ağ trafiği"), el("span", { class: "sub-note", id: "net-now" }, "")]),
      netChart.node,
      el("div", { class: "legend" }, [
        legendKey("--aqua", "İndirme (rx)"),
        legendKey("--violet", "Yükleme (tx)"),
      ]),
    ]),
  ]);

  const disksCard = el("div", { class: "card" }, [el("h3", {}, "Disk kullanımı"), el("div", { id: "disks" })]);
  const hostCard = el("div", { class: "card" }, [
    el("h3", {}, "Sunucu"),
    el("div", { class: "kv", id: "hostinfo" }),
  ]);

  root.appendChild(stats);
  root.appendChild(charts);
  root.appendChild(el("div", { class: "grid cols-2", style: "margin-top:16px" }, [disksCard, hostCard]));

  // Sunucu bilgisi
  document.getElementById("hostinfo").append(
    kv("Ad", host.hostname), kv("İşletim sistemi", host.os), kv("Çekirdek", host.kernel),
    kv("Mimari", host.arch), kv("İşlemci", host.cpuModel), kv("Çekirdek sayısı", String(host.cores || "—")),
  );

  // SSE canlı akış
  const es = new EventSource("/api/metrics/stream");
  es.addEventListener("history", (e) => {
    const d = JSON.parse(e.data);
    if (d.host) { state.host = d.host; }
    for (const s of d.samples || []) feed(s);
  });
  es.addEventListener("sample", (e) => feed(JSON.parse(e.data)));
  es.onerror = () => { /* tarayıcı otomatik yeniden bağlanır */ };

  function feed(s) {
    cpuChart.push(s.t, [s.cpu]);
    netChart.push(s.t, [s.netRx, s.netTx]);
    setStat("cpu", s.cpu.toFixed(0) + "<small>%</small>", s.cpu, s.cpu > 85 ? "crit" : s.cpu > 60 ? "warn" : "");
    const memPct = s.memTotal ? (s.memUsed / s.memTotal) * 100 : 0;
    setStat("mem", fmtBytes(s.memUsed), memPct, memPct > 90 ? "crit" : memPct > 75 ? "warn" : "");
    document.getElementById("sub-mem").textContent = fmtBytes(s.memUsed) + " / " + fmtBytes(s.memTotal);
    const swPct = s.swapTotal ? (s.swapUsed / s.swapTotal) * 100 : 0;
    setStat("swap", s.swapTotal ? fmtBytes(s.swapUsed) : "yok", swPct, swPct > 50 ? "warn" : "");
    document.getElementById("sub-swap").textContent = s.swapTotal ? (fmtBytes(s.swapUsed) + " / " + fmtBytes(s.swapTotal)) : "swap kapalı";
    const loadPct = host.cores ? (s.load1 / host.cores) * 100 : 0;
    setStat("load", s.load1.toFixed(2), loadPct, loadPct > 100 ? "crit" : loadPct > 70 ? "warn" : "");
    document.getElementById("sub-load").textContent = `5dk ${s.load5.toFixed(2)} · 15dk ${s.load15.toFixed(2)} · çalışma ${fmtUptime(s.uptime)}`;
    document.getElementById("cpu-now").textContent = s.cpu.toFixed(1) + "%";
    document.getElementById("net-now").textContent = "↓ " + fmtRate(s.netRx) + "  ↑ " + fmtRate(s.netTx);
    renderDisks(s.disks || []);
  }

  function setStat(id, html, pct, cls) {
    document.getElementById("st-" + id).innerHTML = html;
    const m = document.getElementById("mt-" + id);
    m.className = "meter " + (cls || "");
    m.firstChild.style.width = clamp(pct, 0, 100) + "%";
  }

  function renderDisks(disks) {
    const box = document.getElementById("disks");
    box.innerHTML = "";
    if (!disks.length) { box.appendChild(el("div", { class: "empty" }, "Disk bilgisi yok")); return; }
    for (const d of disks) {
      const pct = d.total ? (d.used / d.total) * 100 : 0;
      const cls = pct > 90 ? "crit" : pct > 75 ? "warn" : "";
      box.appendChild(el("div", { style: "margin-bottom:14px" }, [
        el("div", { style: "display:flex;justify-content:space-between;margin-bottom:6px;font-size:13px" }, [
          el("span", { class: "mono" }, `${d.mount} · ${d.fs}`),
          el("span", { class: "sub-note" }, `${fmtBytes(d.used)} / ${fmtBytes(d.total)} (${pct.toFixed(0)}%)`),
        ]),
        el("div", { class: "meter " + cls }, el("span", { style: `width:${pct}%` })),
      ]));
    }
  }

  return () => es.close();
}

function legendKey(color, label) {
  return el("span", { class: "k" }, [el("span", { class: "swatch", style: `background:var(${color})` }), label]);
}
function kv(k, v) {
  return el("div", { style: "display:flex;justify-content:space-between;gap:16px;padding:6px 0;border-bottom:1px solid var(--border);font-size:13px" }, [
    el("span", { class: "sub-note" }, k),
    el("span", { style: "text-align:right" }, v || "—"),
  ]);
}

/* ================= SÜREÇLER ================= */
async function renderProcesses(root) {
  let filter = "";
  let timer = null;

  root.innerHTML = "";
  const search = el("input", { class: "search", placeholder: "Süreç ara…", type: "search" });
  search.oninput = () => { filter = search.value.toLowerCase(); paint(); };
  const auto = el("label", { style: "display:flex;align-items:center;gap:6px;font-size:13px;color:var(--ink-2)" }, [
    Object.assign(el("input", { type: "checkbox" }), { checked: true, onchange: (e) => e.target.checked ? start() : stop() }),
    "Otomatik yenile",
  ]);
  root.appendChild(el("div", { class: "toolbar" }, [search, el("span", { class: "spacer" }), auto]));

  const tbody = el("tbody");
  root.appendChild(el("div", { class: "table-wrap" }, el("table", {}, [
    el("thead", {}, el("tr", {}, [
      th("PID", "num"), th("Kullanıcı"), th("CPU %", "num"), th("Bellek", "num"), th("Komut"), th(""),
    ])),
    tbody,
  ])));

  let rows = [];
  async function load() {
    try { rows = (await api.get("/processes")).processes || []; paint(); }
    catch (e) { err(e.message); }
  }
  function paint() {
    const list = rows.filter((p) =>
      !filter || String(p.pid).includes(filter) || (p.cmdline || "").toLowerCase().includes(filter) || (p.user || "").toLowerCase().includes(filter)
    ).slice(0, 200);
    tbody.innerHTML = "";
    if (!list.length) { tbody.appendChild(el("tr", {}, el("td", { colspan: "6" }, el("div", { class: "empty" }, "Eşleşen süreç yok")))); return; }
    for (const p of list) {
      const killBtn = el("button", { class: "btn btn-sm btn-danger" }, "Sonlandır");
      killBtn.onclick = () => killProc(p);
      tbody.appendChild(el("tr", {}, [
        el("td", { class: "num" }, String(p.pid)),
        el("td", {}, p.user || "—"),
        el("td", { class: "num" }, (p.cpu || 0).toFixed(1)),
        el("td", { class: "num" }, fmtBytes(p.rss)),
        el("td", { class: "mono truncate", title: p.cmdline }, p.cmdline),
        el("td", {}, el("div", { class: "row-actions" }, killBtn)),
      ]));
    }
  }
  async function killProc(p) {
    const yes = await confirmDanger("Süreci sonlandır", `PID ${p.pid} (${p.name}) sürecine SIGTERM gönderilsin mi?`, "Sonlandır");
    if (!yes) return;
    try { await api.post("/processes/kill", { pid: p.pid, signal: "TERM" }); ok(`PID ${p.pid} sonlandırıldı`); load(); }
    catch (e) { err(e.message); }
  }
  function start() { stop(); timer = setInterval(load, 3000); }
  function stop() { if (timer) clearInterval(timer); timer = null; }

  await load();
  start();
  return stop;
}

/* ================= DOSYALAR ================= */
async function renderFiles(root) {
  let cwd = state.host && state.host.os && state.host.arch ? "/" : "/";
  cwd = "/";

  root.innerHTML = "";
  const crumbs = el("div", { class: "crumbs" });
  const upBtn = el("button", { class: "btn btn-sm" }, "↑ Üst");
  const newDir = el("button", { class: "btn btn-sm" }, "+ Klasör");
  const upload = el("input", { type: "file", hidden: true });
  const uploadBtn = el("button", { class: "btn btn-sm" }, "⇪ Yükle");
  uploadBtn.onclick = () => upload.click();
  upload.onchange = () => doUpload(upload.files[0]);

  root.appendChild(el("div", { class: "toolbar" }, [upBtn, newDir, uploadBtn, upload, el("span", { class: "spacer" }), crumbs]));

  const tbody = el("tbody");
  root.appendChild(el("div", { class: "table-wrap" }, el("table", {}, [
    el("thead", {}, el("tr", {}, [th("Ad"), th("Boyut", "num"), th("İzin"), th("Değişim"), th("")])),
    tbody,
  ])));

  upBtn.onclick = () => { if (cwd !== "/") load(cwd.replace(/\/[^/]+\/?$/, "") || "/"); };
  newDir.onclick = async () => {
    const inp = el("input", { placeholder: "klasör adı" });
    const name = await modal({ title: "Yeni klasör", body: el("div", { class: "field" }, inp), confirmText: "Oluştur", onConfirm: () => inp.value.trim() });
    if (!name) return;
    try { await api.post("/files/mkdir", { path: join(cwd, name) }); ok("Klasör oluşturuldu"); load(cwd); }
    catch (e) { err(e.message); }
  };

  async function doUpload(file) {
    if (!file) return;
    const fd = new FormData(); fd.append("path", cwd); fd.append("file", file);
    try { await api.form("/files/upload", fd); ok(`${file.name} yüklendi`); load(cwd); }
    catch (e) { err(e.message); }
    upload.value = "";
  }

  function paintCrumbs() {
    crumbs.innerHTML = "";
    const parts = cwd.split("/").filter(Boolean);
    const root0 = el("button", {}, "/"); root0.onclick = () => load("/"); crumbs.append(root0);
    let acc = "";
    parts.forEach((p, i) => {
      acc += "/" + p;
      crumbs.append(el("span", { class: "sep" }, "/"));
      const b = el("button", {}, p); const target = acc; b.onclick = () => load(target); crumbs.append(b);
    });
  }

  async function load(path) {
    tbody.innerHTML = `<tr><td colspan="5"><div class="loading">Yükleniyor…</div></td></tr>`;
    let data;
    try { data = await api.get("/files?path=" + encodeURIComponent(path)); }
    catch (e) { err(e.message); return; }
    cwd = data.path; paintCrumbs();
    tbody.innerHTML = "";
    if (!data.entries.length) { tbody.appendChild(el("tr", {}, el("td", { colspan: "5" }, el("div", { class: "empty" }, "Boş klasör")))); return; }
    for (const en of data.entries) {
      const nameBtn = el("button", {}, (en.link ? en.name + " → " + en.link : en.name));
      if (en.isDir) nameBtn.onclick = () => load(join(cwd, en.name));
      else nameBtn.onclick = () => openFile(join(cwd, en.name), en);

      const actions = el("div", { class: "row-actions" });
      if (!en.isDir) {
        const dl = el("button", { class: "btn btn-sm" }, "İndir");
        dl.onclick = () => window.open("/api/files/download?path=" + encodeURIComponent(join(cwd, en.name)), "_blank");
        actions.append(dl);
      }
      const ren = el("button", { class: "btn btn-sm" }, "Yeniden adlandır");
      ren.onclick = () => renameEntry(en);
      const del = el("button", { class: "btn btn-sm btn-danger" }, "Sil");
      del.onclick = () => deleteEntry(en);
      actions.append(ren, del);

      tbody.appendChild(el("tr", { class: "fm-row" }, [
        el("td", {}, el("div", { class: "fm-name" }, [el("span", { class: "ico" }, en.isDir ? "▸" : "·"), nameBtn])),
        el("td", { class: "num" }, en.isDir ? "—" : fmtBytes(en.size)),
        el("td", { class: "mono" }, en.mode),
        el("td", { class: "sub-note" }, en.modTime ? new Date(en.modTime).toLocaleString("tr-TR") : "—"),
        el("td", {}, actions),
      ]));
    }
  }

  async function openFile(path, en) {
    if (en.size > 2 * 1024 * 1024) { toast("Dosya düzenleyici için çok büyük, indiriliyor"); window.open("/api/files/download?path=" + encodeURIComponent(path), "_blank"); return; }
    let data;
    try { data = await api.get("/files/read?path=" + encodeURIComponent(path)); }
    catch (e) { err(e.message); return; }
    showEditor(path, data.content);
  }

  function showEditor(path, content) {
    root.innerHTML = "";
    const ta = el("textarea", { spellcheck: "false" }); ta.value = content;
    const back = el("button", { class: "btn" }, "← Geri");
    const save = el("button", { class: "btn btn-primary" }, "Kaydet");
    back.onclick = () => { renderFiles(root); };
    save.onclick = async () => {
      try { await api.post("/files/write", { path, content: ta.value }); ok("Kaydedildi"); }
      catch (e) { err(e.message); }
    };
    root.appendChild(el("div", { class: "toolbar" }, [back, el("span", { class: "spacer" }), el("span", { class: "mono sub-note" }, path), save]));
    root.appendChild(el("div", { class: "editor" }, ta));
  }

  async function renameEntry(en) {
    const inp = el("input", {}); inp.value = en.name;
    const name = await modal({ title: "Yeniden adlandır", body: el("div", { class: "field" }, inp), confirmText: "Değiştir", onConfirm: () => inp.value.trim() });
    if (!name || name === en.name) return;
    try { await api.post("/files/rename", { from: join(cwd, en.name), to: join(cwd, name) }); ok("Yeniden adlandırıldı"); load(cwd); }
    catch (e) { err(e.message); }
  }
  async function deleteEntry(en) {
    const yes = await confirmDanger("Sil", `"${en.name}" kalıcı olarak silinsin mi?${en.isDir ? " Klasör ve içeriği gider." : ""}`);
    if (!yes) return;
    try { await api.post("/files/delete", { path: join(cwd, en.name) }); ok("Silindi"); load(cwd); }
    catch (e) { err(e.message); }
  }

  await load(cwd);
}

function join(dir, name) { return (dir.endsWith("/") ? dir : dir + "/") + name; }

/* ================= DOCKER ================= */
async function renderDocker(root) {
  root.innerHTML = "";
  const tabs = el("div", { class: "toolbar" });
  const body = el("div");
  root.append(tabs, body);
  let tab = "containers";
  const mk = (id, label) => {
    const b = el("button", { class: "btn btn-sm" + (tab === id ? " btn-primary" : "") }, label);
    b.onclick = () => { tab = id; paintTabs(); draw(); };
    return b;
  };
  function paintTabs() { tabs.innerHTML = ""; tabs.append(mk("containers", "Konteynerler"), mk("images", "İmajlar")); }
  paintTabs();

  async function draw() {
    body.innerHTML = `<div class="loading">Yükleniyor…</div>`;
    try {
      if (tab === "containers") await drawContainers();
      else await drawImages();
    } catch (e) {
      body.innerHTML = "";
      body.appendChild(el("div", { class: "empty" }, e.message));
    }
  }

  async function drawContainers() {
    const data = await api.get("/docker/containers");
    const list = data.containers || [];
    body.innerHTML = "";
    if (!list.length) { body.appendChild(el("div", { class: "empty" }, "Konteyner yok")); return; }
    const tbody = el("tbody");
    for (const c of list) {
      const running = /^up/i.test(c.State || c.Status || "");
      const actions = el("div", { class: "row-actions" });
      const act = (label, action, danger) => {
        const b = el("button", { class: "btn btn-sm" + (danger ? " btn-danger" : "") }, label);
        b.onclick = () => dockerAct(c, action);
        return b;
      };
      if (running) actions.append(act("Durdur", "stop"), act("Yeniden başlat", "restart"));
      else actions.append(act("Başlat", "start"));
      const logsBtn = el("button", { class: "btn btn-sm" }, "Log");
      logsBtn.onclick = () => showLogs(c);
      actions.append(logsBtn, act("Sil", "rm", true));

      tbody.append(el("tr", {}, [
        el("td", {}, badge(running ? "ok" : "", running ? "çalışıyor" : "durdu")),
        el("td", { class: "mono truncate", title: c.Names }, c.Names || c.ID),
        el("td", { class: "mono truncate", title: c.Image }, c.Image),
        el("td", { class: "sub-note truncate", title: c.Status }, c.Status),
        el("td", {}, actions),
      ]));
    }
    body.appendChild(el("div", { class: "table-wrap" }, el("table", {}, [
      el("thead", {}, el("tr", {}, [th("Durum"), th("Ad"), th("İmaj"), th("Bilgi"), th("")])), tbody,
    ])));
  }

  async function drawImages() {
    const data = await api.get("/docker/images");
    const list = data.images || [];
    body.innerHTML = "";
    if (!list.length) { body.appendChild(el("div", { class: "empty" }, "İmaj yok")); return; }
    const tbody = el("tbody");
    for (const im of list)
      tbody.append(el("tr", {}, [
        el("td", { class: "mono truncate" }, (im.Repository || "<none>") + ":" + (im.Tag || "")),
        el("td", { class: "mono" }, (im.ID || "").slice(0, 12)),
        el("td", { class: "num" }, im.Size || "—"),
        el("td", { class: "sub-note" }, im.CreatedSince || ""),
      ]));
    body.appendChild(el("div", { class: "table-wrap" }, el("table", {}, [
      el("thead", {}, el("tr", {}, [th("İmaj"), th("Kimlik"), th("Boyut", "num"), th("Yaş")])), tbody,
    ])));
  }

  async function dockerAct(c, action) {
    if (action === "rm") { const yes = await confirmDanger("Konteyner sil", `${c.Names || c.ID} silinsin mi?`); if (!yes) return; }
    const id = (c.ID || c.Names || "").split(",")[0];
    try { await api.post("/docker/action", { id, action }); ok("İşlem tamam"); draw(); }
    catch (e) { err(e.message); }
  }
  async function showLogs(c) {
    const id = (c.ID || c.Names || "").split(",")[0];
    let data;
    try { data = await api.get("/docker/logs?id=" + encodeURIComponent(id)); }
    catch (e) { err(e.message); return; }
    const pre = el("pre", { class: "terminal", style: "height:50vh" }, data.logs || "(boş)");
    await modal({ title: "Log · " + (c.Names || id), body: pre, confirmText: "Kapat", onConfirm: () => true });
  }

  await draw();
}

/* ================= SERVİSLER ================= */
async function renderServices(root) {
  root.innerHTML = "";
  const search = el("input", { class: "search", placeholder: "Servis ara…", type: "search" });
  const reload = el("button", { class: "btn btn-sm" }, "↻ Yenile");
  root.appendChild(el("div", { class: "toolbar" }, [search, el("span", { class: "spacer" }), reload]));
  const tbody = el("tbody");
  root.appendChild(el("div", { class: "table-wrap" }, el("table", {}, [
    el("thead", {}, el("tr", {}, [th("Durum"), th("Birim"), th("Açıklama"), th("")])), tbody,
  ])));

  let rows = [];
  let filter = "";
  search.oninput = () => { filter = search.value.toLowerCase(); paint(); };
  reload.onclick = load;

  async function load() {
    tbody.innerHTML = `<tr><td colspan="4"><div class="loading">Yükleniyor…</div></td></tr>`;
    try { rows = (await api.get("/services")).services || []; paint(); }
    catch (e) { tbody.innerHTML = ""; tbody.appendChild(el("tr", {}, el("td", { colspan: "4" }, el("div", { class: "empty" }, e.message)))); }
  }
  function paint() {
    const list = rows.filter((s) => !filter || s.unit.toLowerCase().includes(filter) || (s.description || "").toLowerCase().includes(filter));
    tbody.innerHTML = "";
    if (!list.length) { tbody.appendChild(el("tr", {}, el("td", { colspan: "4" }, el("div", { class: "empty" }, "Servis yok")))); return; }
    for (const s of list) {
      const active = s.active === "active";
      const failed = s.active === "failed";
      const actions = el("div", { class: "row-actions" });
      const act = (label, action, danger) => {
        const b = el("button", { class: "btn btn-sm" + (danger ? " btn-danger" : "") }, label);
        b.onclick = () => svcAct(s, action);
        return b;
      };
      if (active) actions.append(act("Yeniden başlat", "restart"), act("Durdur", "stop", true));
      else actions.append(act("Başlat", "start"));
      tbody.append(el("tr", {}, [
        el("td", {}, badge(failed ? "err" : active ? "ok" : "", s.sub || s.active)),
        el("td", { class: "mono truncate", title: s.unit }, s.unit),
        el("td", { class: "sub-note truncate", title: s.description }, s.description),
        el("td", {}, actions),
      ]));
    }
  }
  async function svcAct(s, action) {
    try { await api.post("/services/action", { unit: s.unit, action }); ok(`${s.unit}: ${action}`); setTimeout(load, 400); }
    catch (e) { err(e.message); }
  }
  await load();
}

/* ================= TERMİNAL ================= */
async function renderTerminal(root) {
  root.innerHTML = "";
  let cwd = "/root";
  const out = el("div", { class: "terminal" });
  out.append(el("div", { class: "out" }, "Kaptan terminaline hoş geldin. Komutlar `sh -c` ile çalışır, 60 sn sınır vardır.\n"));
  const input = el("input", { placeholder: "komut yaz ve Enter'a bas…", autofocus: true, spellcheck: "false" });
  const promptEl = el("span", { class: "prompt" }, "❯");
  const row = el("div", { class: "term-input-row" }, [promptEl, input]);
  root.append(out, row);
  input.focus();

  const history = []; let hi = 0;
  input.onkeydown = (e) => {
    if (e.key === "Enter") run(input.value);
    else if (e.key === "ArrowUp") { if (hi > 0) input.value = history[--hi] || ""; e.preventDefault(); }
    else if (e.key === "ArrowDown") { if (hi < history.length) input.value = history[++hi] || ""; e.preventDefault(); }
  };
  root.onclick = (e) => { if (window.getSelection().isCollapsed) input.focus(); };

  async function run(cmd) {
    cmd = cmd.trim();
    input.value = "";
    if (!cmd) return;
    history.push(cmd); hi = history.length;
    if (cmd === "clear") { out.innerHTML = ""; return; }
    // İstemci tarafı basit `cd`: sonraki komutların çalışma dizinini değiştirir.
    if (cmd === "cd" || cmd.startsWith("cd ")) {
      const target = cmd.slice(2).trim() || "/root";
      cwd = target.startsWith("/") ? target : join(cwd, target);
      out.append(el("div", { class: "cmd" }, cmd));
      promptEl.textContent = "❯";
      return;
    }
    out.append(el("div", { class: "cmd" }, cmd));
    const busy = el("div", { class: "out sub-note" }, "…");
    out.append(busy); out.scrollTop = out.scrollHeight;
    try {
      const r = await api.post("/terminal/exec", { command: cmd, cwd });
      busy.remove();
      const o = el("div", { class: "out" + (r.exitCode ? " err" : "") }, r.output || (r.exitCode ? `(çıkış kodu ${r.exitCode})` : "(çıktı yok)"));
      out.append(o);
    } catch (e) { busy.remove(); out.append(el("div", { class: "out err" }, e.message)); }
    out.scrollTop = out.scrollHeight;
  }
}

/* ================= ZAMANLANMIŞ (cron) ================= */
async function renderCron(root) {
  root.innerHTML = "";
  let data;
  try { data = await api.get("/cron"); }
  catch (e) { root.appendChild(el("div", { class: "empty" }, e.message)); return; }
  const ta = el("textarea", { spellcheck: "false", placeholder: "# dakika saat gün ay haftagünü  komut\n# 0 3 * * *  /usr/bin/backup.sh" });
  ta.value = data.content || "";
  const save = el("button", { class: "btn btn-primary" }, "Kaydet");
  save.onclick = async () => {
    try { await api.post("/cron", { content: ta.value }); ok("Crontab kaydedildi"); }
    catch (e) { err(e.message); }
  };
  root.appendChild(el("div", { class: "toolbar" }, [el("span", { class: "sub-note" }, "Geçerli kullanıcının crontab'ı"), el("span", { class: "spacer" }), save]));
  root.appendChild(el("div", { class: "editor" }, ta));
  root.appendChild(el("p", { class: "sub-note" }, "Biçim: dakika saat ayıngünü ay haftanıngünü komut. Örn: her gün 03:00 → 0 3 * * *"));
}

/* ================= AYARLAR ================= */
async function renderSettings(root) {
  root.innerHTML = "";
  const cur = el("input", { type: "password", autocomplete: "current-password" });
  const n1 = el("input", { type: "password", autocomplete: "new-password" });
  const n2 = el("input", { type: "password", autocomplete: "new-password" });
  const save = el("button", { class: "btn btn-primary" }, "Parolayı değiştir");
  save.onclick = async () => {
    if (n1.value !== n2.value) { err("Yeni parolalar uyuşmuyor"); return; }
    if (n1.value.length < 8) { err("Yeni parola en az 8 karakter olmalı"); return; }
    try {
      await api.post("/settings/password", { current: cur.value, new: n1.value });
      ok("Parola değişti — yeniden giriş yapın");
      setTimeout(() => { showLogin(); }, 800);
    } catch (e) { err(e.message); }
  };
  root.appendChild(el("div", { class: "grid cols-2" }, [
    el("div", { class: "card" }, [
      el("h3", {}, "Parola değiştir"),
      field("Mevcut parola", cur),
      field("Yeni parola", n1),
      field("Yeni parola (tekrar)", n2),
      el("div", { style: "margin-top:12px" }, save),
      el("p", { class: "sub-note" }, "Değişiklik tüm oturumları kapatır."),
    ]),
    el("div", { class: "card" }, [
      el("h3", {}, "Hakkında"),
      kv("Panel", "Kaptan " + (state.version || "")),
      kv("Kullanıcı", state.username || "—"),
      kv("Sunucu", (state.host && state.host.hostname) || "—"),
      el("p", { class: "sub-note", style: "margin-top:12px" }, "⚓ Tek binary, sıfır bağımlılık. Verileriniz sunucunuzda kalır."),
    ]),
  ]));
}
function field(label, input) { return el("label", { class: "field" }, [el("span", {}, label), input]); }

/* ---------------- Ortak küçük yardımcılar ---------------- */
function th(label, cls) { return el("th", cls ? { class: cls } : {}, label); }
function badge(kind, text) { return el("span", { class: "badge " + kind }, [el("span", { class: "dot" }), text]); }

/* ---------------- Oturum & önyükleme ---------------- */
const state = { username: null, version: null, host: null };

function showLogin() {
  document.getElementById("app").hidden = true;
  document.getElementById("login").hidden = false;
  document.getElementById("login-pass").value = "";
  setTimeout(() => document.getElementById("login-user").focus(), 30);
}
function showApp() {
  document.getElementById("login").hidden = true;
  document.getElementById("app").hidden = false;
}

async function boot() {
  buildNav();
  wireChrome();
  try {
    const me = await api.get("/me");
    state.username = me.username; state.version = me.version; state.host = me.host;
    document.getElementById("host-name").textContent = (me.host && me.host.hostname) || "";
    showApp();
    const start = (location.hash || "").replace("#", "") || "dashboard";
    navigate(VIEWS.find((v) => v.id === start) ? start : "dashboard");
  } catch {
    showLogin();
  }
}

function buildNav() {
  const nav = document.getElementById("nav");
  nav.innerHTML = "";
  for (const v of VIEWS) {
    const b = el("button", { "data-id": v.id }, [el("span", { class: "ico" }, v.ico), v.label]);
    b.onclick = () => navigate(v.id);
    nav.appendChild(b);
  }
}

function wireChrome() {
  document.getElementById("login-form").onsubmit = async (e) => {
    e.preventDefault();
    const errBox = document.getElementById("login-error");
    errBox.hidden = true;
    try {
      const r = await api.post("/login", {
        username: document.getElementById("login-user").value,
        password: document.getElementById("login-pass").value,
      });
      state.username = r.username;
      await boot();
    } catch (e) {
      errBox.textContent = e.message; errBox.hidden = false;
    }
  };
  document.getElementById("logout").onclick = async () => {
    try { await api.post("/logout"); } catch {}
    showLogin();
  };
  document.getElementById("menu-toggle").onclick = () => document.getElementById("app").classList.toggle("nav-open");
  document.getElementById("scrim").onclick = () => document.getElementById("app").classList.remove("nav-open");

  // Tema
  const saved = localStorage.getItem("kaptan-theme");
  if (saved) document.documentElement.dataset.theme = saved;
  document.getElementById("theme-toggle").onclick = () => {
    const cur = document.documentElement.dataset.theme === "light" ? "dark" : "light";
    document.documentElement.dataset.theme = cur;
    localStorage.setItem("kaptan-theme", cur);
  };

  window.addEventListener("hashchange", () => {
    const id = (location.hash || "").replace("#", "");
    if (id && id !== current && VIEWS.find((v) => v.id === id)) navigate(id);
  });
}

boot();

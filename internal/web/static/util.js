// Küçük DOM ve biçimlendirme yardımcıları.

// el(tag, attrs, children) — hızlı element oluşturucu.
export function el(tag, attrs = {}, children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === false || v === null || v === undefined) continue;
    if (k === "class") node.className = v;
    else if (k === "style") node.setAttribute("style", v);
    else if (k in node && k !== "list") node[k] = v;
    else node.setAttribute(k, v);
  }
  append(node, children);
  return node;
}
function append(node, children) {
  if (children === undefined || children === null) return;
  if (Array.isArray(children)) { for (const c of children) append(node, c); return; }
  if (children instanceof Node) node.appendChild(children);
  else node.appendChild(document.createTextNode(String(children)));
}

// h — SVG için ad alanı bilinçli element oluşturucu.
const SVGNS = "http://www.w3.org/2000/svg";
export function h(tag, attrs = {}) {
  const node = document.createElementNS(SVGNS, tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === false || v === null || v === undefined) continue;
    node.setAttribute(k, v);
  }
  return node;
}

export function fmtBytes(n) {
  n = Number(n) || 0;
  const u = ["B", "KB", "MB", "GB", "TB", "PB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  const dec = n < 10 && i > 0 ? 1 : 0;
  return n.toFixed(dec) + " " + u[i];
}

export function fmtRate(bytesPerSec) {
  return fmtBytes(bytesPerSec) + "/s";
}
export const fmtRateShort = fmtRate;

export function fmtUptime(sec) {
  sec = Number(sec) || 0;
  const d = Math.floor(sec / 86400);
  const hh = Math.floor((sec % 86400) / 3600);
  const mm = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}g ${hh}s`;
  if (hh > 0) return `${hh}s ${mm}d`;
  return `${mm}d`;
}

export function clamp(v, lo, hi) { return Math.max(lo, Math.min(hi, v)); }

export function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

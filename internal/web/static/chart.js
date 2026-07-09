// AreaChart — bağımlılıksız SVG alan grafiği.
// dataviz kurallarına uyar: 2px çizgi, ~%10 alan dolgusu, ince ızgara,
// crosshair + tooltip. Sabit pencerede kayan zaman serisi tutar.
import { h, fmtBytes, fmtRate } from "./util.js";

const WINDOW = 150;      // saklanan azami nokta
const VB_W = 600;        // viewBox genişliği (responsive; CSS gerçek boyutu belirler)
const VB_H = 200;
const PAD = { t: 12, r: 12, b: 4, l: 4 };

export class AreaChart {
  constructor({ series, colors, max = null, unit = "", rate = false }) {
    this.series = series;
    this.colors = colors;
    this.fixedMax = max;
    this.unit = unit;
    this.rate = rate;
    this.data = []; // {t, v:[...]}

    this.svg = h("svg", {
      class: "chart", viewBox: `0 0 ${VB_W} ${VB_H}`,
      preserveAspectRatio: "none", role: "img",
    });
    this.gGrid = h("g");
    this.gArea = h("g");
    this.gLine = h("g");
    this.crosshair = h("line", { stroke: "var(--muted)", "stroke-width": "1", "stroke-dasharray": "3 3", opacity: "0" });
    this.svg.append(this.gGrid, this.gArea, this.gLine, this.crosshair);

    this.tip = document.createElement("div");
    Object.assign(this.tip.style, {
      position: "absolute", pointerEvents: "none", background: "var(--surface-2)",
      border: "1px solid var(--border-strong)", borderRadius: "8px", padding: "6px 9px",
      font: "12px var(--font)", color: "var(--ink)", whiteSpace: "nowrap", opacity: "0",
      transform: "translate(-50%, -120%)", zIndex: "3", boxShadow: "var(--shadow)",
    });

    this.node = document.createElement("div");
    this.node.style.position = "relative";
    this.node.append(this.svg, this.tip);

    this.svg.addEventListener("mousemove", (e) => this._hover(e));
    this.svg.addEventListener("mouseleave", () => this._hideTip());
  }

  push(t, values) {
    this.data.push({ t, v: values.map((x) => Number(x) || 0) });
    if (this.data.length > WINDOW) this.data.splice(0, this.data.length - WINDOW);
    this._draw();
  }

  _bounds() {
    let max = this.fixedMax || 0;
    if (!this.fixedMax) {
      for (const d of this.data) for (const v of d.v) if (v > max) max = v;
      max = max <= 0 ? 1 : max * 1.15; // tepe için hava payı
    }
    return { max };
  }

  _xy(i, v, max) {
    const n = Math.max(this.data.length - 1, 1);
    const x = PAD.l + (i / n) * (VB_W - PAD.l - PAD.r);
    const y = PAD.t + (1 - v / max) * (VB_H - PAD.t - PAD.b);
    return [x, y];
  }

  _draw() {
    const { max } = this._bounds();
    // Izgara: 4 yatay hat
    this.gGrid.replaceChildren();
    for (let g = 0; g <= 4; g++) {
      const y = PAD.t + (g / 4) * (VB_H - PAD.t - PAD.b);
      this.gGrid.append(h("line", {
        x1: PAD.l, x2: VB_W - PAD.r, y1: y, y2: y,
        stroke: "var(--grid)", "stroke-width": "1", "vector-effect": "non-scaling-stroke",
      }));
    }

    this.gArea.replaceChildren();
    this.gLine.replaceChildren();
    if (this.data.length < 2) return;

    for (let s = 0; s < this.series.length; s++) {
      const color = `var(${this.colors[s]})`;
      let line = "", area = "";
      this.data.forEach((d, i) => {
        const [x, y] = this._xy(i, d.v[s], max);
        line += (i === 0 ? "M" : "L") + x.toFixed(1) + " " + y.toFixed(1) + " ";
        area += (i === 0 ? "M" : "L") + x.toFixed(1) + " " + y.toFixed(1) + " ";
      });
      const [xEnd] = this._xy(this.data.length - 1, 0, max);
      const [xStart] = this._xy(0, 0, max);
      area += `L${xEnd.toFixed(1)} ${VB_H - PAD.b} L${xStart.toFixed(1)} ${VB_H - PAD.b} Z`;

      this.gArea.append(h("path", { d: area, fill: color, opacity: "0.1" }));
      this.gLine.append(h("path", {
        d: line, fill: "none", stroke: color, "stroke-width": "2",
        "stroke-linejoin": "round", "stroke-linecap": "round", "vector-effect": "non-scaling-stroke",
      }));
    }
  }

  _hover(e) {
    if (this.data.length < 2) return;
    const rect = this.svg.getBoundingClientRect();
    const frac = (e.clientX - rect.left) / rect.width;
    const idx = Math.round(frac * (this.data.length - 1));
    const d = this.data[Math.max(0, Math.min(this.data.length - 1, idx))];
    if (!d) return;
    const { max } = this._bounds();
    const [x] = this._xy(idx, 0, max);
    // crosshair viewBox koordinatında
    this.crosshair.setAttribute("x1", x); this.crosshair.setAttribute("x2", x);
    this.crosshair.setAttribute("y1", PAD.t); this.crosshair.setAttribute("y2", VB_H - PAD.b);
    this.crosshair.setAttribute("opacity", "1");

    const fmt = (v) => this.rate ? fmtRate(v) : (this.unit === "%" ? v.toFixed(1) + "%" : fmtBytes(v));
    const time = new Date(d.t).toLocaleTimeString("tr-TR");
    const lines = this.series.map((s, i) =>
      `<span style="color:var(--muted)">${s}</span> ${fmt(d.v[i])}`).join("<br>");
    this.tip.innerHTML = `<div style="color:var(--muted);margin-bottom:2px">${time}</div>${lines}`;
    this.tip.style.left = ((idx / (this.data.length - 1)) * rect.width) + "px";
    this.tip.style.top = "8px";
    this.tip.style.opacity = "1";
  }

  _hideTip() {
    this.tip.style.opacity = "0";
    this.crosshair.setAttribute("opacity", "0");
  }
}

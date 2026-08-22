// Hand-rolled SVG for the two Usage charts.
//
// No chart library. The repo has no charting dependency and this needs two shapes
// on a few dozen points, so adding one would put ~200KB into the Wails bundle to
// save about a hundred lines.
//
// The palette is the teal ramp from tokens.css. Green is reserved for interaction
// in this design system and must never encode a value.

import { setTip } from "./tooltip";
import type { UsageDateStat, UsageModelStat } from "../types";

export const SERIES = [
  "#01333a",
  "#1f6e77",
  "#3d848b",
  "#5c9aa0",
  "#9dc2c5",
  "#d9e7e8",
] as const;

const NS = "http://www.w3.org/2000/svg";

function svg<K extends keyof SVGElementTagNameMap>(
  tag: K,
  attrs: Record<string, string | number> = {},
): SVGElementTagNameMap[K] {
  const el = document.createElementNS(NS, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
  return el;
}

// A <title> child is the SVG spelling of the same tooltip WKWebView does not
// draw, so the shared data-tip mechanism is used here too.
function titled(el: SVGElement, text: string): SVGElement {
  setTip(el, text);
  return el;
}

export function formatTokens(n: number): string {
  if (n >= 1e9) return `${(n / 1e9).toFixed(2)}B`;
  if (n >= 1e6) return `${(n / 1e6).toFixed(1)}M`;
  if (n >= 1e3) return `${(n / 1e3).toFixed(1)}K`;
  return String(Math.round(n));
}

export function formatUSD(c: number): string {
  return `$${c.toLocaleString("en-US", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}

const dayMonth = (d: string) => `${d.slice(8, 10)}/${d.slice(5, 7)}`;

/**
 * Cost per day.
 *
 * Days with no priced usage contribute 0 to the line, which is honest here: the
 * point is the shape of spend over time, and a gap would read as missing data
 * rather than as a quiet day. Per-model "unpriced" is surfaced by the banner.
 */
export function renderCostLine(days: UsageDateStat[]): SVGSVGElement {
  const W = 760;
  const H = 318;
  const L = 54;
  const B = 28;
  const T = 12;
  const g = svg("svg", { viewBox: `0 0 ${W} ${H}` });
  if (days.length === 0) return g;

  const costs = days.map((d) => d.cost ?? 0);
  const max = Math.max(...costs, 0.0001);
  const x = (i: number) => L + (i * (W - L - 10)) / Math.max(days.length - 1, 1);
  const y = (v: number) => T + (1 - v / max) * (H - T - B);

  for (let k = 0; k <= 5; k++) {
    const gy = T + (k * (H - T - B)) / 5;
    g.append(svg("line", { x1: L, x2: W - 10, y1: gy, y2: gy, class: "gl" }));
    const label = svg("text", { x: L - 8, y: gy + 3, class: "ax", "text-anchor": "end" });
    label.textContent = `$${(max * (1 - k / 5)).toFixed(max < 10 ? 1 : 0)}`;
    g.append(label);
  }

  const pts = costs.map((c, i) => [x(i), y(c)] as const);
  const line = pts.map((p) => p.join(",")).join(" ");
  if (pts.length > 1) {
    g.append(
      svg("polygon", {
        points: `${line} ${x(days.length - 1)},${y(0)} ${x(0)},${y(0)}`,
        fill: SERIES[1],
        "fill-opacity": 0.12,
      }),
    );
    g.append(
      svg("polyline", {
        points: line,
        fill: "none",
        stroke: SERIES[1],
        "stroke-width": 2,
        "stroke-linejoin": "round",
        "stroke-linecap": "round",
      }),
    );
  }

  const step = Math.ceil(days.length / 10);
  pts.forEach((p, i) => {
    const d = days[i];
    const dot = svg("circle", {
      cx: p[0],
      cy: p[1],
      r: days.length > 40 ? 2 : 3.5,
      fill: "var(--white)",
      stroke: SERIES[1],
      "stroke-width": 2,
    });
    const cost = d.cost === null ? "chưa định giá" : formatUSD(d.cost);
    const tipText = `${d.date} — ${cost} · ${formatTokens(billable(d))} token`;
    g.append(titled(dot, tipText));
    // A 3.5px dot is too small to hit reliably, so each day also gets an
    // invisible full-height column to hover.
    const band = (W - L - 10) / Math.max(days.length, 1);
    g.append(
      titled(
        svg("rect", {
          x: p[0] - band / 2,
          y: T,
          width: band,
          height: H - T - B,
          fill: "transparent",
        }),
        tipText,
      ),
    );
    if (i % step === 0 || i === days.length - 1) {
      const t = svg("text", { x: p[0], y: H - 8, class: "ax", "text-anchor": "middle" });
      t.textContent = dayMonth(d.date);
      g.append(t);
    }
  });
  return g;
}

function billable(s: { inputTokens: number; outputTokens: number; cacheWrite: number }): number {
  return s.inputTokens + s.outputTokens + s.cacheWrite;
}

export interface DonutSlice {
  label: string;
  tokens: number;
  cost: number | null;
}

/** Top models plus an explicit remainder, so nothing vanishes into rounding. */
export function donutSlices(models: UsageModelStat[], top = 5): DonutSlice[] {
  const head = models.slice(0, top).map((m) => ({
    label: m.model,
    tokens: billable(m),
    cost: m.cost,
  }));
  const rest = models.slice(top);
  if (rest.length === 0) return head;
  // The remainder's cost is null only when every model in it is unpriced; one
  // priced model in the tail still yields a real subtotal.
  const priced = rest.filter((m) => m.cost !== null);
  head.push({
    label: `khác (${rest.length})`,
    tokens: rest.reduce((a, m) => a + billable(m), 0),
    cost: priced.length ? priced.reduce((a, m) => a + (m.cost ?? 0), 0) : null,
  });
  return head;
}

export function renderModelDonut(slices: DonutSlice[]): SVGSVGElement {
  const R = 76;
  const r = 48;
  const cx = 92;
  const cy = 92;
  const g = svg("svg", { viewBox: "0 0 184 184" });
  const total = slices.reduce((a, s) => a + s.tokens, 0);
  if (total <= 0) return g;

  let a0 = -Math.PI / 2;
  slices.forEach((s, i) => {
    if (s.tokens <= 0) return;
    const share = s.tokens / total;
    const colour = SERIES[i % SERIES.length];
    // A single slice covering the whole circle cannot be drawn as an arc: start
    // and end coincide and the path collapses. Two strokes draw the ring instead.
    if (share > 0.9999) {
      g.append(
        svg("circle", {
          cx,
          cy,
          r: (R + r) / 2,
          fill: "none",
          stroke: colour,
          "stroke-width": R - r,
        }),
      );
      return;
    }
    const a1 = a0 + share * Math.PI * 2;
    const big = a1 - a0 > Math.PI ? 1 : 0;
    g.append(
      titled(
        svg("path", {
          fill: colour,
          d: [
            `M ${cx + R * Math.cos(a0)} ${cy + R * Math.sin(a0)}`,
            `A ${R} ${R} 0 ${big} 1 ${cx + R * Math.cos(a1)} ${cy + R * Math.sin(a1)}`,
            `L ${cx + r * Math.cos(a1)} ${cy + r * Math.sin(a1)}`,
            `A ${r} ${r} 0 ${big} 0 ${cx + r * Math.cos(a0)} ${cy + r * Math.sin(a0)} Z`,
          ].join(" "),
        }),
        `${s.label} — ${(share * 100).toFixed(1)}%`,
      ),
    );
    a0 = a1;
  });

  const value = svg("text", {
    x: cx,
    y: cy - 1,
    "text-anchor": "middle",
    "font-size": 18,
    "font-weight": 600,
    fill: "var(--ink-900)",
  });
  value.textContent = formatTokens(total);
  const caption = svg("text", {
    x: cx,
    y: cy + 15,
    "text-anchor": "middle",
    "font-size": 9,
    fill: "var(--ink-400)",
  });
  caption.textContent = "token tính phí";
  g.append(value, caption);
  return g;
}

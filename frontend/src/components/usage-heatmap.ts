// A calendar of daily token spend, in the shape of a GitHub contribution graph.
//
// Hand-rolled SVG for the same reason as usage-charts.ts: the repo has no
// charting dependency and this is a few hundred rectangles.
//
// The palette is the teal ramp from tokens.css. Green is reserved for
// interaction in this design system and must never encode a value.

import { setTip } from "./tooltip";
import { formatTokens, formatUSD } from "./usage-charts";
import type { UsageDateStat } from "../types";

/** Columns drawn. 53 is the fewest that always covers a full calendar year. */
export const WEEKS = 53;

/** Least to most. Days with no session, and days that spent nothing, are off this ramp. */
export const LEVELS = ["#d9e7e8", "#9dc2c5", "#3d848b", "#1f6e77", "#01333a"] as const;

const DAY_MS = 86_400_000;
const CELL = 11;
const PITCH = 14;
const LEFT = 34;
const TOP = 22;

const MONTHS = ["Th1", "Th2", "Th3", "Th4", "Th5", "Th6",
  "Th7", "Th8", "Th9", "Th10", "Th11", "Th12"];

/** Sunday, Monday, ... — only the three GitHub labels are drawn. */
const WEEKDAYS = ["", "T2", "", "T4", "", "T6", ""];

export interface Cell {
  /** UTC calendar day, YYYY-MM-DD. */
  date: string;
  /** Column. 0 is the oldest week. */
  week: number;
  /** Row. 0 is Sunday. */
  day: number;
  /**
   * null when no session ran that day.
   *
   * The whole point of the grid: this is not the same as a day that ran sessions
   * and billed nothing, and the two must never share a colour.
   */
  stat: UsageDateStat | null;
}

const billable = (s: UsageDateStat) => s.inputTokens + s.outputTokens + s.cacheWrite;

function toMs(date: string): number {
  return Date.UTC(+date.slice(0, 4), +date.slice(5, 7) - 1, +date.slice(8, 10));
}

function toISO(ms: number): string {
  return new Date(ms).toISOString().slice(0, 10);
}

/** The Sunday that opens the grid, so `today` lands in the last column. */
export function gridStart(today: string): number {
  const end = toMs(today);
  const sunday = end - new Date(end).getUTCDay() * DAY_MS;
  return sunday - (WEEKS - 1) * 7 * DAY_MS;
}

/**
 * One cell per day from `gridStart` to `today`, inclusive.
 *
 * Days past today are left out rather than drawn empty: an unwritten future
 * would otherwise read as a run of quiet days.
 */
export function buildCells(days: UsageDateStat[], today: string): Cell[] {
  const byDate = new Map(days.map((d) => [d.date, d]));
  const start = gridStart(today);
  const end = toMs(today);
  const cells: Cell[] = [];
  for (let week = 0; week < WEEKS; week++) {
    for (let day = 0; day < 7; day++) {
      const ms = start + (week * 7 + day) * DAY_MS;
      if (ms > end) break;
      const date = toISO(ms);
      cells.push({ date, week, day, stat: byDate.get(date) ?? null });
    }
  }
  return cells;
}

/**
 * Colour cuts at the quintiles of the days that actually spent tokens.
 *
 * A max-based ramp would flatten a year into one dark square and three hundred
 * pale ones: a single 40M-token day is ordinary and the median sits two orders
 * below it.
 */
export function thresholds(values: number[]): number[] {
  const sorted = [...values].filter((v) => v > 0).sort((a, b) => a - b);
  if (sorted.length === 0) return [];
  return [1, 2, 3, 4].map(
    (k) => sorted[Math.min(sorted.length - 1, Math.floor((sorted.length * k) / 5))],
  );
}

/** 0..4 into LEVELS. Called only for days that spent something. */
export function levelOf(tokens: number, cuts: number[]): number {
  let level = 0;
  while (level < cuts.length && tokens >= cuts[level]) level++;
  return level;
}

/** How many days in the grid ran at least one session. Shown beside the title. */
export function activeDays(cells: Cell[]): number {
  return cells.filter((c) => c.stat !== null).length;
}

export function cellTip(cell: Cell): string {
  if (!cell.stat) return `${cell.date} — không có phiên`;
  const cost = cell.stat.cost === null ? "chưa định giá" : formatUSD(cell.stat.cost);
  return `${cell.date} — ${formatTokens(billable(cell.stat))} token · ${cost}`;
}

const NS = "http://www.w3.org/2000/svg";

function svg<K extends keyof SVGElementTagNameMap>(
  tag: K,
  attrs: Record<string, string | number> = {},
): SVGElementTagNameMap[K] {
  const el = document.createElementNS(NS, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
  return el;
}

export function renderTokenHeatmap(cells: Cell[]): SVGSVGElement {
  const W = LEFT + WEEKS * PITCH;
  const H = TOP + 7 * PITCH;
  const g = svg("svg", { viewBox: `0 0 ${W} ${H}`, role: "img" });
  g.setAttribute("aria-label", `Token theo ngày, ${WEEKS} tuần gần nhất`);
  if (cells.length === 0) return g;

  const cuts = thresholds(cells.map((c) => (c.stat ? billable(c.stat) : 0)));

  for (const [row, label] of WEEKDAYS.entries()) {
    if (!label) continue;
    const t = svg("text", {
      x: LEFT - 8,
      y: TOP + row * PITCH + CELL - 2,
      class: "ax",
      "text-anchor": "end",
    });
    t.textContent = label;
    g.append(t);
  }

  g.append(...monthLabels(cells));

  for (const cell of cells) {
    const rect = svg("rect", {
      x: LEFT + cell.week * PITCH,
      y: TOP + cell.day * PITCH,
      width: CELL,
      height: CELL,
      rx: 2,
    });
    paintCell(rect, cell, cuts);
    setTip(rect, cellTip(cell));
    g.append(rect);
  }
  return g;
}

function paintCell(rect: SVGRectElement, cell: Cell, cuts: number[]): void {
  if (!cell.stat) {
    rect.setAttribute("fill", "var(--white)");
    rect.setAttribute("stroke", "var(--gray-200)");
    return;
  }
  const tokens = billable(cell.stat);
  // A session that billed nothing is a real, distinct state. It is drawn as a
  // hard outline rather than a pale fill: every pale fill this design has to
  // offer sits within a shade of the bottom of the teal ramp, and at 11px the
  // two would read as the same square.
  if (tokens === 0) {
    rect.setAttribute("fill", "var(--white)");
    rect.setAttribute("stroke", "var(--ink-400)");
    return;
  }
  rect.setAttribute("fill", LEVELS[levelOf(tokens, cuts)]);
}

/**
 * A label above the column a month opens in.
 *
 * The partial month the grid starts inside gets none: its name would sit above a
 * column whose days mostly belong to the month before it.
 */
function monthLabels(cells: Cell[]): SVGElement[] {
  return cells
    .filter((c) => c.date.slice(8) === "01")
    .map((c) => {
      const t = svg("text", { x: LEFT + c.week * PITCH, y: TOP - 8, class: "ax" });
      t.textContent = MONTHS[+c.date.slice(5, 7) - 1];
      return t;
    });
}

/** The "Ít → Nhiều" ramp key. Does not cover the two off-ramp states; the card's note does. */
export function renderHeatmapLegend(): HTMLElement {
  const wrap = document.createElement("div");
  wrap.className = "hm-legend";
  wrap.append(caption("Ít"));
  for (const colour of LEVELS) {
    const swatch = document.createElement("i");
    swatch.style.background = colour;
    wrap.append(swatch);
  }
  wrap.append(caption("Nhiều"));
  return wrap;
}

function caption(text: string): HTMLElement {
  const span = document.createElement("span");
  span.textContent = text;
  return span;
}

import { describe, expect, it } from "vitest";

import {
  activeDays,
  buildCells,
  cellTip,
  gridStart,
  levelOf,
  LEVELS,
  renderTokenHeatmap,
  thresholds,
  WEEKS,
  type Cell,
} from "./usage-heatmap";
import type { UsageDateStat } from "../types";

const day = (date: string, tokens: number, cost: number | null = 1): UsageDateStat => ({
  date,
  inputTokens: tokens,
  outputTokens: 0,
  cacheWrite: 0,
  cacheRead: 0,
  requests: 1,
  unpricedRequests: 0,
  unpricedTokens: 0,
  cost,
});

const TODAY = "2026-08-27";

describe("buildCells", () => {
  it("opens on a Sunday 53 weeks back and closes on today", () => {
    const cells = buildCells([], TODAY);
    expect(new Date(gridStart(TODAY)).getUTCDay()).toBe(0);
    expect(cells[0].date).toBe("2025-08-24");
    expect(cells[cells.length - 1].date).toBe(TODAY);
    expect(cells[cells.length - 1].week).toBe(WEEKS - 1);
  });

  it("draws no square for a day that has not happened yet", () => {
    const cells = buildCells([], TODAY);
    expect(cells.some((c) => c.date > TODAY)).toBe(false);
  });

  // The line this grid exists to hold. A day nobody worked and a day that worked
  // for free are different facts, and one colour for both would erase the second.
  it("separates a day with no session from a session that billed nothing", () => {
    const cells = buildCells([day("2026-08-20", 0)], TODAY);
    const quiet = cells.find((c) => c.date === "2026-08-20") as Cell;
    const absent = cells.find((c) => c.date === "2026-08-19") as Cell;
    expect(quiet.stat).not.toBeNull();
    expect(absent.stat).toBeNull();
    expect(cellTip(absent)).toContain("không có phiên");
    expect(cellTip(quiet)).toContain("0 token");
  });

  it("counts only days that ran a session", () => {
    const cells = buildCells([day("2026-08-20", 0), day("2026-08-21", 5)], TODAY);
    expect(activeDays(cells)).toBe(2);
  });
});

describe("colour scale", () => {
  it("ignores days with no spend when cutting the quintiles", () => {
    expect(thresholds([0, 0, 0])).toEqual([]);
    expect(thresholds([10, 20, 30, 40, 50])).toEqual([20, 30, 40, 50]);
  });

  it("puts the busiest day on the darkest step and never above it", () => {
    const cuts = thresholds([10, 20, 30, 40, 50]);
    expect(levelOf(10, cuts)).toBe(0);
    expect(levelOf(50, cuts)).toBe(4);
    expect(levelOf(1e9, cuts)).toBe(4);
  });
});

describe("renderTokenHeatmap", () => {
  it("gives every square a tooltip, including the empty ones", () => {
    const cells = buildCells([day("2026-08-25", 1200, 3.5)], TODAY);
    const svg = renderTokenHeatmap(cells);
    const rects = [...svg.querySelectorAll("rect")];
    expect(rects).toHaveLength(cells.length);
    expect(rects.every((r) => r.getAttribute("data-tip"))).toBe(true);
  });

  it("keeps an unpriced day off the money format rather than calling it free", () => {
    const cells = buildCells([day("2026-08-25", 1200, null)], TODAY);
    const cell = cells.find((c) => c.date === "2026-08-25") as Cell;
    expect(cellTip(cell)).toContain("chưa định giá");
    expect(cellTip(cell)).not.toContain("$0.00");
  });
});

describe("month labels", () => {
  it("names all twelve months and skips the partial one the grid opens in", () => {
    const svg = renderTokenHeatmap(buildCells([], TODAY));
    const labels = [...svg.querySelectorAll("text")]
      .map((t) => t.textContent)
      .filter((t) => t?.startsWith("Th"));
    expect(labels).toEqual([
      "Th9", "Th10", "Th11", "Th12", "Th1", "Th2",
      "Th3", "Th4", "Th5", "Th6", "Th7", "Th8",
    ]);
  });
});

describe("fill states", () => {
  const fillOf = (svg: SVGSVGElement, date: string) => {
    const i = buildCells(FIXTURE, TODAY).findIndex((c) => c.date === date);
    const rect = svg.querySelectorAll("rect")[i];
    return [rect.getAttribute("fill"), rect.getAttribute("stroke")];
  };
  const FIXTURE = [day("2026-08-20", 0), day("2026-08-21", 5_000_000)];

  // The invariant the whole card exists for. Three states, three appearances --
  // and none of them may collapse into another under a refactor.
  it("draws absent, zero-token and spending days differently", () => {
    const svg = renderTokenHeatmap(buildCells(FIXTURE, TODAY));
    const absent = fillOf(svg, "2026-08-19");
    const quiet = fillOf(svg, "2026-08-20");
    const spent = fillOf(svg, "2026-08-21");

    expect(absent).toEqual(["var(--white)", "var(--gray-200)"]);
    expect(quiet).toEqual(["var(--white)", "var(--ink-400)"]);
    expect(spent[0]).toBe(LEVELS[LEVELS.length - 1]);
    expect(new Set([absent[1], quiet[1], spent[0]]).size).toBe(3);
  });

  // A pale ramp step must never be reachable by a day that spent nothing.
  it("keeps a zero-token day off the colour ramp entirely", () => {
    const svg = renderTokenHeatmap(buildCells(FIXTURE, TODAY));
    expect(LEVELS).not.toContain(fillOf(svg, "2026-08-20")[0]);
  });
});

describe("edge todays", () => {
  it("closes the grid on a lone Sunday cell", () => {
    const cells = buildCells([], "2026-08-30");
    expect(new Date(gridStart("2026-08-30")).getUTCDay()).toBe(0);
    expect(cells).toHaveLength(WEEKS * 7 - 6);
    expect(cells.filter((c) => c.week === WEEKS - 1)).toHaveLength(1);
  });

  it("closes the grid on a full Saturday week", () => {
    const cells = buildCells([], "2026-09-05");
    expect(cells).toHaveLength(WEEKS * 7);
    expect(cells.filter((c) => c.week === WEEKS - 1)).toHaveLength(7);
  });

  it("keeps 29 February inside a leap window", () => {
    expect(buildCells([], "2024-03-05").some((c) => c.date === "2024-02-29")).toBe(true);
  });

  // 53 weeks spans a January twice. Both are real; labelling one would be a lie
  // about which end of the grid the reader is looking at.
  it("names January twice when the window straddles two of them", () => {
    const svg = renderTokenHeatmap(buildCells([], "2026-01-01"));
    const labels = [...svg.querySelectorAll("text")]
      .map((t) => t.textContent)
      .filter((t) => t?.startsWith("Th"));
    expect(labels.filter((t) => t === "Th1")).toHaveLength(2);
  });
});

describe("degenerate scales", () => {
  // Pinned so the behaviour is on record as chosen, not stumbled into: with no
  // distribution to speak of, the busiest day still reads as the busiest day.
  it("puts the only active day on the darkest step", () => {
    const cuts = thresholds([42]);
    expect(cuts).toEqual([42, 42, 42, 42]);
    expect(levelOf(42, cuts)).toBe(4);
  });

  it("still orders two active days apart", () => {
    const cuts = thresholds([10, 90]);
    expect(levelOf(10, cuts)).toBeLessThan(levelOf(90, cuts));
  });
});

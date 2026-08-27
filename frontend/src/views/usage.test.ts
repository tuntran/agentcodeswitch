import { describe, expect, it, vi } from "vitest";

// Same reason as accounts.test.ts: the view reaches Wails through src/bindings.ts
// and nothing else, so stubbing that module keeps the generated bindings out.
vi.mock("../bindings", () => ({
  getUsage: vi.fn(),
  listUsageSources: vi.fn(),
}));

import { getUsage, listUsageSources } from "../bindings";
import { costNode, renderUsage } from "./usage";
import { donutSlices, formatTokens, formatUSD } from "../components/usage-charts";
import type { UsageModelStat } from "../types";

const model = (name: string, tokens: number, cost: number | null): UsageModelStat => ({
  model: name,
  inputTokens: tokens,
  outputTokens: 0,
  cacheWrite: 0,
  cacheRead: 0,
  requests: 1,
  unpricedRequests: cost === null ? 1 : 0,
  unpricedTokens: cost === null ? tokens : 0,
  cost,
});

describe("costNode", () => {
  // The load-bearing test of this view. These two states must never collapse:
  // one means "acs does not know the price", the other means "this was free".
  it("renders an unknown price as an em dash, never as zero", () => {
    const el = costNode(null);
    expect(el.textContent).toBe("—");
    expect(el.querySelector(".absent")).not.toBeNull();
  });

  it("renders a real zero as money", () => {
    expect(costNode(0).textContent).toBe("$0.00");
  });

  it("formats money with two decimals", () => {
    expect(costNode(2555.2249).textContent).toBe("$2,555.22");
  });
});

describe("donutSlices", () => {
  it("keeps the tail as an explicit remainder", () => {
    const models = Array.from({ length: 8 }, (_, i) => model(`m${i}`, 100 - i, 1));
    const slices = donutSlices(models, 5);
    expect(slices).toHaveLength(6);
    expect(slices[5].label).toBe("khác (3)");
    // Nothing may vanish into the gap between the top five and the total.
    const total = slices.reduce((a, s) => a + s.tokens, 0);
    expect(total).toBe(models.reduce((a, m) => a + m.inputTokens, 0));
  });

  it("does not invent a price for a wholly unpriced remainder", () => {
    const models = [
      ...Array.from({ length: 5 }, (_, i) => model(`m${i}`, 100, 1)),
      model("gpt-5.6-sol", 50, null),
      model("<synthetic>", 10, null),
    ];
    expect(donutSlices(models, 5)[5].cost).toBeNull();
  });

  it("keeps a subtotal when part of the remainder is priced", () => {
    const models = [
      ...Array.from({ length: 5 }, (_, i) => model(`m${i}`, 100, 1)),
      model("gpt-5.6-sol", 50, null),
      model("claude-haiku-4-5", 10, 0.5),
    ];
    expect(donutSlices(models, 5)[5].cost).toBe(0.5);
  });

  it("has no remainder when everything fits", () => {
    expect(donutSlices([model("a", 1, 1)], 5)).toHaveLength(1);
  });
});

describe("formatting", () => {
  it("abbreviates large token counts", () => {
    expect(formatTokens(999)).toBe("999");
    expect(formatTokens(1500)).toBe("1.5K");
    expect(formatTokens(92_828_070)).toBe("92.8M");
    expect(formatTokens(2_829_459_397)).toBe("2.83B");
  });

  it("groups thousands in money", () => {
    expect(formatUSD(2555.2249)).toBe("$2,555.22");
  });
});

describe("refresh", () => {
  it("asks for a fresh scan instead of the cached report", async () => {
    vi.mocked(listUsageSources).mockResolvedValue([
      { name: "com", foreign: false, exists: true },
    ]);
    vi.mocked(getUsage).mockResolvedValue({
      schemaVersion: 1,
      source: "com",
      generatedAt: "2026-08-27T09:00:00Z",
      window: {},
      raw: false,
      summary: {
        inputTokens: 0, outputTokens: 0, cacheWrite: 0, cacheRead: 0,
        requests: 0, unpricedRequests: 0, unpricedTokens: 0,
      },
      cost: 0,
      unpricedModels: [],
      byDate: [],
      byProject: [],
      byModel: [],
      filesScanned: 0,
      recordsKept: 0,
      skippedLines: 0,
      advisorIterations: 0,
    });

    const container = document.createElement("div");
    document.body.replaceChildren(container);
    renderUsage(container, "com");
    const btn = await vi.waitFor(() => {
      const b = container.querySelector<HTMLButtonElement>(".toolbar__refresh");
      if (!b) throw new Error("no refresh button");
      return b;
    });

    btn.click();
    // force=true is the whole point: without it the backend keeps serving the
    // report it scanned when the window opened.
    await vi.waitFor(() => expect(getUsage).toHaveBeenLastCalledWith("com", false, true));
  });
});

describe("empty range", () => {
  // The heatmap deliberately ignores the range picker, so the one moment it is
  // most useful is when the picker found nothing: it shows where the data is.
  it("still draws the heatmap when the selected window is empty", async () => {
    const old = new Date(Date.now() - 200 * 86_400_000).toISOString().slice(0, 10);
    const zero = {
      inputTokens: 0, outputTokens: 0, cacheWrite: 0, cacheRead: 0,
      requests: 0, unpricedRequests: 0, unpricedTokens: 0,
    };
    vi.mocked(listUsageSources).mockResolvedValue([
      { name: "com", foreign: false, exists: true },
    ]);
    vi.mocked(getUsage).mockResolvedValue({
      schemaVersion: 1, source: "com", generatedAt: "", window: {}, raw: false,
      summary: { ...zero, inputTokens: 900, requests: 3 },
      cost: 1, unpricedModels: [],
      byDate: [{ ...zero, date: old, inputTokens: 900, requests: 3, cost: 1 }],
      byProject: [], byModel: [],
      filesScanned: 1, recordsKept: 3, skippedLines: 0, advisorIterations: 0,
    });

    const container = document.createElement("div");
    document.body.replaceChildren(container);
    renderUsage(container, "com");

    await vi.waitFor(() => {
      expect(container.querySelector(".empty-state")).not.toBeNull();
      expect(container.querySelector(".hm-legend")).not.toBeNull();
    });
  });
});

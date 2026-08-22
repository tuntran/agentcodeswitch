import { describe, expect, it } from "vitest";
import { costNode } from "./usage";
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

import { describe, expect, it } from "vitest";
import { rangeLabel, resolveRange, shiftDate } from "./date-range";

describe("resolveRange", () => {
  const today = "2026-08-22";

  it("counts every preset back from today", () => {
    expect(resolveRange("today", today, { since: "", until: "" }))
      .toEqual({ since: "2026-08-22", until: "2026-08-22" });
    expect(resolveRange("7d", today, { since: "", until: "" }))
      .toEqual({ since: "2026-08-16", until: "2026-08-22" });
    // "1 tháng" is a rolling 30-day window, not the calendar month. Mixing the
    // two would make one preset mean something different from its neighbours.
    expect(resolveRange("30d", today, { since: "", until: "" }))
      .toEqual({ since: "2026-07-24", until: "2026-08-22" });
  });

  it("passes custom bounds through untouched", () => {
    const custom = { since: "2026-01-01", until: "2026-02-01" };
    expect(resolveRange("custom", today, custom)).toEqual(custom);
  });

  it("crosses month and year boundaries", () => {
    expect(shiftDate("2026-03-01", -1)).toBe("2026-02-28");
    expect(shiftDate("2026-01-01", -1)).toBe("2025-12-31");
  });
});

describe("rangeLabel", () => {
  // Unbounded on both sides is a state, not a pair of dates, so it reads as a
  // word and the caller drops tabular figures for it.
  it("says Tất cả when nothing is bounded", () => {
    expect(rangeLabel({ since: "", until: "" }))
      .toEqual({ text: "Tất cả", unbounded: true });
  });

  it("marks a half-open range rather than inventing the missing end", () => {
    expect(rangeLabel({ since: "", until: "2026-08-15" }).text).toBe("… → 15/08");
    expect(rangeLabel({ since: "2026-08-01", until: "" }).text).toBe("01/08 → …");
  });

  it("collapses a single day", () => {
    expect(rangeLabel({ since: "2026-08-22", until: "2026-08-22" }).text).toBe("22/08");
  });

  it("shows both ends of a real range", () => {
    const got = rangeLabel({ since: "2026-08-16", until: "2026-08-22" });
    expect(got).toEqual({ text: "16/08 → 22/08", unbounded: false });
  });
});

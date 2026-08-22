import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { installTooltips, resetTooltipsForTest, setTip } from "./tooltip";

// WKWebView renders no tooltip for `title`, so these assertions are the only
// thing standing between a hover hint and silence in the shipped app.
describe("tooltip", () => {
  beforeEach(() => {
    resetTooltipsForTest();
    document.body.replaceChildren();
    installTooltips();
  });
  afterEach(() => resetTooltipsForTest());

  const hover = (el: Element, x = 20, y = 20) =>
    el.dispatchEvent(
      new MouseEvent("mouseover", { bubbles: true, clientX: x, clientY: y }),
    );
  const tipEl = () => document.querySelector<HTMLElement>(".tip");

  it("shows the text of the hovered element", () => {
    const el = document.createElement("span");
    setTip(el, "gộp từ 63 đường dẫn cwd");
    document.body.append(el);

    hover(el);
    expect(tipEl()?.hidden).toBe(false);
    expect(tipEl()?.textContent).toBe("gộp từ 63 đường dẫn cwd");
  });

  it("works on SVG, where the charts live", () => {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    const circle = document.createElementNS("http://www.w3.org/2000/svg", "circle");
    setTip(circle, "2026-08-22 — $274.61 · 5.1M token");
    svg.append(circle);
    document.body.append(svg);

    hover(circle);
    expect(tipEl()?.textContent).toContain("$274.61");
  });

  it("finds the tip on an ancestor when the cursor is over a child", () => {
    const outer = document.createElement("div");
    setTip(outer, "outer");
    const inner = document.createElement("b");
    outer.append(inner);
    document.body.append(outer);

    hover(inner);
    expect(tipEl()?.textContent).toBe("outer");
  });

  it("hides on mouseout and on Escape", () => {
    const el = document.createElement("span");
    setTip(el, "x");
    document.body.append(el);

    hover(el);
    el.dispatchEvent(new MouseEvent("mouseout", { bubbles: true }));
    expect(tipEl()?.hidden).toBe(true);

    hover(el);
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    expect(tipEl()?.hidden).toBe(true);
  });

  it("ignores elements with no tip", () => {
    const el = document.createElement("span");
    document.body.append(el);
    hover(el);
    expect(tipEl()).toBeNull();
  });

  // Installing twice happens whenever the view remounts; stacked listeners would
  // show the same tooltip several times over.
  it("installs only once", () => {
    installTooltips();
    installTooltips();
    const el = document.createElement("span");
    setTip(el, "once");
    document.body.append(el);
    hover(el);
    expect(document.querySelectorAll(".tip")).toHaveLength(1);
  });
});

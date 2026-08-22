// A tooltip the app actually shows.
//
// WKWebView, which is what Wails embeds on macOS, does not render the native
// tooltip for a `title` attribute -- Safari implements that at the application
// layer, not in the web view. Every `title=` in this app was therefore silent.
//
// One listener pair on the document handles every target, so components only have
// to set `data-tip` and nothing has to be torn down when a view is replaced.
// Works on SVG as well as HTML because the attribute is read with getAttribute.

const ATTR = "data-tip";
const OFFSET = 12;

let tip: HTMLElement | null = null;
let installed = false;

/** Marks an element as having a tooltip. Use instead of `title`. */
export function setTip(el: Element, text: string): void {
  el.setAttribute(ATTR, text);
}

/**
 * Installs the document-level handlers. Idempotent, so a view that mounts twice
 * does not stack listeners.
 */
export function installTooltips(doc: Document = document): void {
  if (installed) return;
  installed = true;

  doc.addEventListener("mouseover", (e) => {
    const target = tipTarget(e.target);
    if (!target) return;
    show(doc, target.getAttribute(ATTR) ?? "", e as MouseEvent);
  });
  doc.addEventListener("mousemove", (e) => {
    if (!tip || tip.hidden) return;
    // Follow the cursor: chart points are a few pixels across, and a tooltip
    // anchored to the element would cover its neighbours.
    place(e as MouseEvent);
  });
  doc.addEventListener("mouseout", (e) => {
    if (tipTarget(e.target)) hide();
  });
  // Any scroll or key press invalidates the position rather than moving it.
  doc.addEventListener("scroll", hide, true);
  doc.addEventListener("keydown", hide);
}

function tipTarget(node: EventTarget | null): Element | null {
  if (!(node instanceof Element)) return null;
  return node.closest(`[${ATTR}]`);
}

function show(doc: Document, text: string, e: MouseEvent): void {
  if (!text) return;
  if (!tip) {
    tip = doc.createElement("div");
    tip.className = "tip";
    tip.setAttribute("role", "tooltip");
    doc.body.append(tip);
  }
  tip.textContent = text;
  tip.hidden = false;
  place(e);
}

function hide(): void {
  if (tip) tip.hidden = true;
}

/** Places the tooltip beside the cursor, flipping when it would leave the window. */
function place(e: MouseEvent): void {
  if (!tip) return;
  const box = tip.getBoundingClientRect();
  let x = e.clientX + OFFSET;
  let y = e.clientY + OFFSET;
  if (x + box.width > window.innerWidth - 8) x = e.clientX - box.width - OFFSET;
  if (y + box.height > window.innerHeight - 8) y = e.clientY - box.height - OFFSET;
  tip.style.left = `${Math.max(8, x)}px`;
  tip.style.top = `${Math.max(8, y)}px`;
}

/** Test seam: drops the singleton so each test starts clean. */
export function resetTooltipsForTest(): void {
  tip?.remove();
  tip = null;
  installed = false;
}

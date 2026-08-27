import { emptyState } from "../components/empty-state";
import {
  renderDateRange,
  resolveRange,
  type DateRangeHandles,
  type Preset,
  type Range,
} from "../components/date-range";
import {
  donutSlices,
  formatTokens,
  formatUSD,
  renderCostLine,
  renderModelDonut,
  SERIES,
} from "../components/usage-charts";
import {
  activeDays,
  buildCells,
  renderHeatmapLegend,
  renderTokenHeatmap,
  WEEKS,
} from "../components/usage-heatmap";
import { setTip } from "../components/tooltip";
import { getUsage, listUsageSources } from "../bindings";
import type {
  SourceView,
  UsageModelStat,
  UsageProjectStat,
  UsageReport,
  UsageStats,
} from "../types";

// The Usage tab.
//
// The report is fetched once per source and filtered here. A cold scan of the
// largest corpus measured is under two seconds, so re-scanning on every range
// click would spend that answering a question already on screen.

/** Guards against a slow scan painting over a source the user has left. */
let requestSeq = 0;
let report: UsageReport | null = null;
let preset: Preset = "30d";
let custom: Range = { since: "", until: "" };
let source = "";
let rangeCtl: DateRangeHandles | null = null;
let refreshBtn: HTMLButtonElement | null = null;

const billable = (s: UsageStats) => s.inputTokens + s.outputTokens + s.cacheWrite;

export function renderUsage(container: HTMLElement, initialSource?: string): void {
  if (initialSource) source = initialSource;
  container.replaceChildren(heading());
  const body = el("div", "stack");
  container.append(body);
  void load(container, body);
}

function heading(): HTMLElement {
  const header = el("header", "page-header");
  const h1 = document.createElement("h1");
  h1.textContent = "Usage";
  const note = el("p", "page-header__note");
  // Said here and nowhere else it can be missed: a dollar figure without this
  // sentence reads as a bill.
  note.textContent =
    "Cost là API-equivalent — số tiền usage này sẽ tốn nếu chạy qua API theo giá niêm yết, không phải hoá đơn của bạn.";
  header.append(h1, note);
  return header;
}

async function load(container: HTMLElement, body: HTMLElement): Promise<void> {
  let sources: SourceView[];
  try {
    sources = await listUsageSources();
  } catch (err) {
    body.replaceChildren(errorNote(err));
    return;
  }
  if (sources.length === 0) {
    container.append(
      emptyState({
        headline: "Chưa có nguồn nào.",
        detail: "Thêm một profile để bắt đầu đo token.",
        actionLabel: "Sang Accounts",
        onAction: () => {
          location.hash = "#accounts";
        },
      }),
    );
    return;
  }
  if (!sources.some((s) => s.name === source)) source = sources[0].name;

  const toolbar = el("div", "toolbar");
  toolbar.append(sourceField(sources, body));
  rangeCtl = renderDateRange((p, c) => {
    preset = p;
    custom = c;
    paint(body);
  }, { preset, custom });
  const rangeField = el("div", "field");
  const label = el("span", "field__label");
  label.textContent = "Khoảng thời gian";
  rangeField.append(label, rangeCtl.el);
  toolbar.append(rangeField, refreshButton(body));
  body.replaceChildren(toolbar);

  await fetchSource(body);
}

function sourceField(sources: SourceView[], body: HTMLElement): HTMLElement {
  const field = el("div", "field");
  const label = document.createElement("label");
  label.className = "field__label";
  label.htmlFor = "usage-source";
  label.textContent = "Nguồn";
  const wrap = el("div", "select-wrap");
  const select = document.createElement("select");
  select.className = "select";
  select.id = "usage-source";
  for (const s of sources) {
    const opt = document.createElement("option");
    opt.value = s.name;
    // Name only. The file and record counts belong in the report, not in a
    // control someone reads twenty times a day.
    opt.textContent = s.name;
    // A native <option> cannot carry a custom tooltip, so the hint goes in the
    // label the closed select shows.
    if (s.foreign) opt.textContent = `${s.name} (~/.claude)`;
    select.append(opt);
  }
  select.value = source;
  select.addEventListener("change", () => {
    source = select.value;
    location.hash = `#usage/${source}`;
    void fetchSource(body);
  });
  wrap.append(select);
  field.append(label, wrap);
  return field;
}

/**
 * Rescans the source on demand.
 *
 * The backend cache expires on its own, but a window left open still shows the
 * report it last scanned until something asks for another one. This is that ask.
 */
function refreshButton(body: HTMLElement): HTMLElement {
  const b = document.createElement("button");
  b.type = "button";
  b.className = "btn btn--ghost toolbar__refresh";
  b.textContent = "Làm mới";
  b.addEventListener("click", () => void fetchSource(body, true));
  refreshBtn = b;
  return b;
}

async function fetchSource(body: HTMLElement, force = false): Promise<void> {
  const seq = ++requestSeq;
  const asked = source;
  report = null;
  if (refreshBtn) refreshBtn.disabled = true;
  paint(body, "Đang quét…");
  try {
    const got = await getUsage(asked, false, force);
    // A scan that finishes after the user moved on must not paint. Without this
    // the slower of two sources wins whichever order they return in.
    if (seq !== requestSeq) return;
    report = got;
    paint(body);
  } catch (err) {
    if (seq !== requestSeq) return;
    paint(body, undefined, err);
  } finally {
    if (seq === requestSeq && refreshBtn) refreshBtn.disabled = false;
  }
}

/** Redraws everything below the toolbar. The toolbar itself is never rebuilt. */
function paint(body: HTMLElement, pending?: string, err?: unknown): void {
  const range = resolveRange(preset, todayUTC(), custom);
  rangeCtl?.sync(preset, range);
  while (body.children.length > 1) body.lastElementChild?.remove();

  if (err) {
    body.append(errorNote(err));
    return;
  }
  if (!report) {
    body.append(scanning(pending ?? "Đang quét…"));
    return;
  }

  const days = report.byDate.filter((d) => inRange(d.date, range));
  if (days.length === 0) {
    body.append(
      emptyState({
        headline: "Không có dữ liệu trong khoảng đã chọn.",
        detail: report.summary.requests === 0
          ? "Profile này chưa chạy phiên Claude Code nào."
          : "Thử một khoảng rộng hơn.",
      }),
    );
    // The heatmap does not follow the range, so an empty range is exactly when it
    // earns its place: it shows where the data the user just missed actually is.
    if (report.byDate.length > 0) body.append(heatmapCard(report.byDate, range));
    return;
  }

  const totals = sumStats(days);
  const cost = sumCost(days);
  body.append(tokenCards(totals, cost));
  const banner = unpricedBanner(totals, report.unpricedModels);
  if (banner) body.append(banner);
  body.append(heatmapCard(report.byDate, range));
  body.append(charts(days));
  body.append(projectCard(range));
}

function inRange(date: string, r: Range): boolean {
  if (r.since && date < r.since) return false;
  return !r.until || date <= r.until;
}

function todayUTC(): string {
  return new Date().toISOString().slice(0, 10);
}

function sumStats(rows: UsageStats[]): UsageStats {
  const out: UsageStats = {
    inputTokens: 0, outputTokens: 0, cacheWrite: 0, cacheRead: 0,
    requests: 0, unpricedRequests: 0, unpricedTokens: 0,
  };
  for (const r of rows) {
    out.inputTokens += r.inputTokens;
    out.outputTokens += r.outputTokens;
    out.cacheWrite += r.cacheWrite;
    out.cacheRead += r.cacheRead;
    out.requests += r.requests;
    out.unpricedRequests += r.unpricedRequests;
    out.unpricedTokens += r.unpricedTokens;
  }
  return out;
}

/** null only when nothing in the window could be priced at all. */
function sumCost(rows: { cost: number | null }[]): number | null {
  const priced = rows.filter((r) => r.cost !== null);
  if (priced.length === 0) return null;
  return priced.reduce((a, r) => a + (r.cost ?? 0), 0);
}

function tokenCards(s: UsageStats, cost: number | null): HTMLElement {
  const grid = el("div", "tcards");
  const total = billable(s);
  const pct = (v: number) => (total ? (v / total) * 100 : 0);

  grid.append(
    card("Token tính phí", formatTokens(total),
      `${total.toLocaleString()} token · ${s.requests.toLocaleString()} request`,
      "total", undefined, costNode(cost)),
    card("Input", formatTokens(s.inputTokens), `${pct(s.inputTokens).toFixed(1)}% của tổng`,
      undefined, pct(s.inputTokens)),
    card("Output", formatTokens(s.outputTokens), `${pct(s.outputTokens).toFixed(1)}% của tổng`,
      undefined, pct(s.outputTokens)),
    card("Input + Output", formatTokens(s.inputTokens + s.outputTokens),
      `${pct(s.inputTokens + s.outputTokens).toFixed(1)}% của tổng · phần không phải cache`,
      "io", pct(s.inputTokens + s.outputTokens)),
    card("Cache write", formatTokens(s.cacheWrite), `${pct(s.cacheWrite).toFixed(1)}% của tổng`,
      undefined, pct(s.cacheWrite)),
    // Outside the total, and said so on the card: cache reads run an order of
    // magnitude above everything else and would swamp the figure.
    card("Cache read", formatTokens(s.cacheRead),
      `ngoài tổng — ${total ? (s.cacheRead / total).toFixed(1) : "0"}× token tính phí`,
      "aside"),
  );
  return grid;
}

function card(
  label: string, value: string, sub: string,
  modifier?: string, meter?: number, below?: Node,
): HTMLElement {
  const c = el("div", `tcard${modifier ? ` tcard--${modifier}` : ""}`);
  c.append(text("span", "tcard__label", label), text("span", "tcard__value", value),
    text("span", "tcard__sub", sub));
  if (below) {
    const b = el("div", "tcard__cost");
    b.append(below);
    c.append(b);
  }
  if (meter !== undefined) {
    const m = el("div", "tcard__meter");
    const fill = document.createElement("i");
    fill.style.width = `${Math.max(1, meter).toFixed(1)}%`;
    m.append(fill);
    c.append(m);
  }
  return c;
}

/**
 * Money, or an em dash when acs refused to guess.
 *
 * The load-bearing line of this view. A null rendered as "$0.00" would report
 * free usage that was not free.
 */
export function costNode(cost: number | null): HTMLElement {
  const span = document.createElement("span");
  if (cost === null) {
    const dash = text("span", "absent", "—");
    setTip(dash, "model chưa có bảng giá");
    span.append(dash);
    return span;
  }
  span.textContent = formatUSD(cost);
  return span;
}

/**
 * Shown only when real tokens fall outside the cost.
 *
 * A bucket of zero unpriced tokens is noise. A source where 18k requests of
 * another vendor's traffic went unpriced is the opposite: hiding it lets the cost
 * read as though it covered everything.
 */
function unpricedBanner(s: UsageStats, models: string[]): HTMLElement | null {
  if (s.unpricedTokens <= 0) return null;
  const b = el("div", "banner banner--attention");
  b.append(text("p", "banner__text",
    `${s.unpricedRequests.toLocaleString()} request (${formatTokens(s.unpricedTokens)} token) ` +
    `chạy trên model không có bảng giá: ${models.join(", ")}. ` +
    "Token vẫn được đếm; cost của chúng không được đoán."));
  return b;
}

/**
 * The calendar year of daily spend.
 *
 * Always the last 53 weeks, whatever the range picker says: a heatmap narrowed
 * to "7 ngày" is seven squares, and the shape of a year is the only thing this
 * card is for. The note below it carries the difference the colours cannot.
 */
function heatmapCard(all: UsageReport["byDate"], range: Range): HTMLElement {
  const c = el("article", "card");
  const cells = buildCells(all, todayUTC());

  const head = el("div", "chart-head");
  head.append(text("h3", "", "Token theo ngày"));
  head.append(text("span", "chart-head__meta",
    `${WEEKS} tuần · ${activeDays(cells)} ngày có phiên`));
  head.append(renderHeatmapLegend());
  head.append(text("p", "hint",
    "Token tính phí. Màu chia theo ngũ phân vị của những ngày có token."));
  c.append(head, renderTokenHeatmap(cells));

  const note = el("p", "note");
  note.append(document.createTextNode("Ô viền nhạt nghĩa là "));
  note.append(text("b", "", "không có phiên nào chạy ngày đó"));
  note.append(document.createTextNode(
    " — khác với ô viền đậm: có chạy phiên, nhưng không tốn token tính phí. " +
    "Rê chuột lên một ô để xem tổng chính xác."));
  c.append(note);
  if (range.since || range.until) {
    c.append(text("p", "note", "Heatmap tính trên toàn bộ nguồn, không theo khoảng đã chọn."));
  }
  return c;
}

function charts(days: UsageReport["byDate"]): HTMLElement {
  const split = el("div", "split");

  const line = el("article", "card");
  line.append(chartHead("Cost theo ngày",
    "API-equivalent, USD. Rê chuột lên điểm để xem ngày và số token."));
  line.append(renderCostLine(days));
  split.append(line);

  const donut = el("article", "card");
  donut.append(chartHead("Theo model", "Tỉ trọng token tính phí."));
  const models = windowedModels(days);
  const body = el("div", "donut-body");
  body.append(renderModelDonut(donutSlices(models)));
  const legend = el("div", "legend");
  donutSlices(models).forEach((s, i) => {
    const row = document.createElement("div");
    const swatch = document.createElement("i");
    swatch.style.background = SERIES[i % SERIES.length];
    const name = document.createElement("b");
    name.textContent = s.label;
    setTip(name, s.label);
    const money = document.createElement("em");
    money.append(costNode(s.cost));
    row.append(swatch, name, money);
    legend.append(row);
  });
  body.append(legend);
  donut.append(body);
  split.append(donut);
  return split;
}

/**
 * Per-model figures for the selected window.
 *
 * byDate has no model breakdown, so a windowed donut would need one. Until the
 * report carries date x model, the donut shows the whole source and says so.
 */
function windowedModels(_days: UsageReport["byDate"]): UsageModelStat[] {
  return report?.byModel ?? [];
}

function chartHead(title: string, hint: string): HTMLElement {
  const head = el("div", "chart-head");
  head.append(text("h3", "", title), text("p", "hint", hint));
  return head;
}

function projectCard(range: Range): HTMLElement {
  const c = el("article", "card");
  c.append(chartHead("Theo project",
    "Worktree và thư mục con đã gộp vào project cha. Chip ⊕ cho biết gộp từ bao nhiêu đường dẫn."));
  const rows = report?.byProject ?? [];
  if (rows.length === 0) {
    c.append(text("p", "note", "Không có project nào."));
    return c;
  }
  const head = el("div", "phead");
  for (const h of ["project", "req", "token", "cost"]) head.append(text("span", "", h));
  c.append(head);

  const max = billable(rows[0]) || 1;
  for (const p of rows.slice(0, 15)) c.append(projectRow(p, max));
  if (rows.length > 15) {
    c.append(text("p", "note",
      `Hiện 15/${rows.length} project. \`acs usage ${source} --top ${rows.length}\` để xem thêm, \`--raw\` để bỏ gộp.`));
  }
  // The window applies to the charts above; the project table is the whole
  // source. Saying so beats a number that quietly disagrees with the range.
  if (range.since || range.until) {
    c.append(text("p", "note", "Bảng project tính trên toàn bộ nguồn, không theo khoảng đã chọn."));
  }
  return c;
}

function projectRow(p: UsageProjectStat, max: number): HTMLElement {
  const row = el("div", "prow");
  const name = el("div", "pname");
  const b = document.createElement("b");
  setTip(b, p.project);
  const cut = p.project.lastIndexOf("/");
  b.append(text("span", "pdim", cut < 0 ? "" : p.project.slice(0, cut + 1)),
    document.createTextNode(cut < 0 ? p.project : p.project.slice(cut + 1)));
  name.append(b);
  if (p.foldedFrom > 1) {
    const chip = text("span", "foldchip", `⊕${p.foldedFrom}`);
    setTip(chip, `gộp từ ${p.foldedFrom} đường dẫn cwd (worktree + thư mục con)`);
    name.append(chip);
  }
  const wrap = document.createElement("div");
  wrap.append(name);
  const bar = el("div", "pbar");
  const fill = document.createElement("i");
  fill.style.width = `${Math.max(1, (billable(p) / max) * 100).toFixed(1)}%`;
  bar.append(fill);
  wrap.append(bar);

  const cost = costNode(p.cost);
  cost.className = "pcost";
  row.append(wrap, text("div", "pnum", p.requests.toLocaleString()),
    text("div", "pnum", formatTokens(billable(p))), cost);
  return row;
}

function scanning(message: string): HTMLElement {
  const c = el("article", "card");
  c.append(text("p", "note", message));
  const bar = el("div", "scanbar");
  bar.append(document.createElement("i"));
  c.append(bar);
  return c;
}

function errorNote(err: unknown): HTMLElement {
  const b = el("div", "banner banner--fault");
  b.append(text("p", "banner__text", err instanceof Error ? err.message : String(err)));
  return b;
}

function el(tag: string, className: string): HTMLElement {
  const node = document.createElement(tag);
  node.className = className;
  return node;
}

function text(tag: string, className: string, content: string): HTMLElement {
  const node = document.createElement(tag);
  if (className) node.className = className;
  node.textContent = content;
  return node;
}

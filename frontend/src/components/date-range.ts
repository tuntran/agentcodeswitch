// The date range control for the Usage tab: four presets plus a popover picker.
//
// Pure DOM, no Wails import, so vitest can drive it without the generated
// bindings existing.

/** The presets, in ascending window size. */
export type Preset = "today" | "7d" | "30d" | "custom";

export interface Range {
  /** UTC YYYY-MM-DD, or "" for unbounded on that side. */
  since: string;
  until: string;
}

const PRESETS: ReadonlyArray<[Preset, string]> = [
  ["today", "Hôm nay"],
  ["7d", "7 ngày"],
  // A rolling 30-day window, not the calendar month. The three presets are one
  // series of windows counted back from today, and mixing a calendar month into
  // that would make "1 tháng" mean something different from its neighbours.
  ["30d", "1 tháng"],
  ["custom", "Tuỳ chọn"],
];

/** Shifts a YYYY-MM-DD date by whole days, in UTC. */
export function shiftDate(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** Resolves a preset to a concrete range. `custom` passes its bounds through. */
export function resolveRange(
  preset: Preset,
  today: string,
  custom: Range,
): Range {
  switch (preset) {
    case "today":
      return { since: today, until: today };
    case "7d":
      return { since: shiftDate(today, -6), until: today };
    case "30d":
      return { since: shiftDate(today, -29), until: today };
    default:
      return custom;
  }
}

/**
 * The text shown beside the buttons.
 *
 * Unbounded on both sides is a state, not a pair of dates, so it reads as a word.
 * The caller styles it differently for the same reason.
 */
export function rangeLabel(r: Range): { text: string; unbounded: boolean } {
  const dm = (d: string) => `${d.slice(8, 10)}/${d.slice(5, 7)}`;
  if (!r.since && !r.until) return { text: "Tất cả", unbounded: true };
  if (!r.since) return { text: `… → ${dm(r.until)}`, unbounded: false };
  if (!r.until) return { text: `${dm(r.since)} → …`, unbounded: false };
  if (r.since === r.until) return { text: dm(r.since), unbounded: false };
  return { text: `${dm(r.since)} → ${dm(r.until)}`, unbounded: false };
}

export interface DateRangeHandles {
  el: HTMLElement;
  /** Repaints the pressed state and the label without rebuilding the DOM. */
  sync: (preset: Preset, range: Range) => void;
}

/**
 * Builds the control once. It is never rebuilt on re-render: recreating the
 * popover under an open date input would drop focus mid-interaction.
 */
export function renderDateRange(
  onChange: (preset: Preset, custom: Range) => void,
  initial: { preset: Preset; custom: Range },
): DateRangeHandles {
  let custom = { ...initial.custom };
  const el = document.createElement("div");
  el.className = "range";

  const wrap = document.createElement("div");
  wrap.className = "range__wrap";
  const pop = buildPopover(
    () => custom,
    (next) => {
      custom = next;
      onChange("custom", custom);
    },
    () => setOpen(false),
  );

  const buttons = new Map<Preset, HTMLButtonElement>();
  for (const [key, label] of PRESETS) {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = label;
    b.dataset.preset = key;
    buttons.set(key, b);
    if (key !== "custom") {
      b.addEventListener("click", () => {
        setOpen(false);
        onChange(key, custom);
      });
      el.append(b);
      continue;
    }
    b.setAttribute("aria-haspopup", "dialog");
    b.setAttribute("aria-expanded", "false");
    b.addEventListener("click", (e) => {
      e.stopPropagation();
      setOpen(pop.hidden);
      onChange("custom", custom);
    });
    wrap.append(b, pop);
    el.append(wrap);
  }

  // Plain text, not a control: it reports the active range and nothing more.
  const out = document.createElement("span");
  out.className = "range__out";
  el.append(out);

  function setOpen(open: boolean): void {
    pop.hidden = !open;
    buttons.get("custom")?.setAttribute("aria-expanded", String(open));
  }
  // Both listeners sit on `document`, not on `el`, so dropping the control from
  // the DOM does not take them with it -- every remount would stack another pair
  // driving detached nodes. Each retires itself once its own control is gone,
  // which costs the caller no teardown call it would have to remember to make.
  const dismiss = (): void => {
    if (!el.isConnected) {
      document.removeEventListener("click", dismiss);
      document.removeEventListener("keydown", onEscape);
      return;
    }
    setOpen(false);
  };
  const onEscape = (e: KeyboardEvent): void => {
    if (e.key === "Escape") dismiss();
  };
  document.addEventListener("click", dismiss);
  document.addEventListener("keydown", onEscape);

  return {
    el,
    sync(preset, range) {
      for (const [key, b] of buttons) {
        b.setAttribute("aria-pressed", String(key === preset));
      }
      const { text, unbounded } = rangeLabel(range);
      out.textContent = text;
      out.classList.toggle("range__out--unbounded", unbounded);
    },
  };
}

function buildPopover(
  read: () => Range,
  write: (r: Range) => void,
  close: () => void,
): HTMLElement {
  const pop = document.createElement("div");
  pop.className = "pop";
  pop.hidden = true;
  pop.setAttribute("role", "dialog");
  // Clicks inside must not reach the document handler that closes it.
  pop.addEventListener("click", (e) => e.stopPropagation());

  const title = document.createElement("div");
  title.className = "pop__title";
  title.textContent = "Khoảng tuỳ chọn";
  pop.append(title, field("Từ", "since", read, write), field("Đến", "until", read, write));

  const foot = document.createElement("div");
  foot.className = "pop__foot";
  const note = document.createElement("span");
  note.className = "pop__note";
  note.textContent = "bỏ trống = không giới hạn";
  const done = document.createElement("button");
  done.type = "button";
  done.className = "btn btn--primary";
  done.textContent = "Xong";
  done.addEventListener("click", close);
  foot.append(note, done);
  pop.append(foot);
  return pop;
}

function field(
  label: string,
  key: keyof Range,
  read: () => Range,
  write: (r: Range) => void,
): HTMLElement {
  const row = document.createElement("div");
  row.className = "pop__row";
  const l = document.createElement("label");
  l.textContent = label;
  const input = document.createElement("input");
  input.type = "date";
  l.htmlFor = `usage-range-${key}`;
  input.id = l.htmlFor;
  input.value = read()[key];
  input.addEventListener("change", () => write({ ...read(), [key]: input.value }));
  row.append(l, input);
  return row;
}

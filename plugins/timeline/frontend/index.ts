import { css, definePlugin, html, PhxElement } from "@phoedox/sdk";

/**
 * The timeline block: dated events with an optional end, a colour and a
 * description. The vertical layout is shown here as HTML, so titles and
 * descriptions keep their Markdown, @entry mentions and [[page]] links; the
 * horizontal layout (and every place without this element: the app, exports,
 * publications) shows the SVG of backend/timeline.go. Parse follows that
 * file rule for rule.
 */

export interface TLDate { y: number; m: number; d: number; prec: 1 | 2 | 3 }
export interface TLEvent { from: TLDate; to?: TLDate; open: boolean; title: string; text: string; color: string; line: number; entry?: string }
/** A from: source (ADR-0105): every date attribute of a kind, one attribute, or a range of two. */
export interface TLSource { kind: string; attr: string; end: string; color: string; line: number }
export interface Timeline {
  title: string; layout: "vertical" | "horizontal"; group: "year" | "month" | "none"; order: "asc" | "desc"; events: TLEvent[];
  sources: TLSource[]; only: "" | "future" | "past";
}
export interface GraphEntry { kind: string; slug: string; name: string; attrs: Record<string, unknown> }
export interface Problem { line: number; key: TextKey; params?: Record<string, string | number> }

export const MAX_EVENTS = 300;
export const COLORS = ["blue", "green", "orange", "purple", "pink", "red", "yellow", "gray"];
const DATE = String.raw`(\d{4}-\d{2}-\d{2}|\d{4}-\d{2}|\d{1,2}\.\d{1,2}\.\d{4}|\d{1,2}\.\d{4}|\d{4})`;
const optionRe = /^(title|layout|group|order|from|only)\s*:\s*(.*)$/;
const identRe = /^[a-z][a-z0-9_-]*$/;
const isoRe = /^(\d{4})-(\d{2})(?:-(\d{2}))?(?:[T ].*)?$/;
const eventRe = new RegExp(String.raw`^${DATE}(?:\s*(?:–|—|-|\.\.|bis|to)\s*(${DATE.slice(1, -1)}|today|heute|now|jetzt))?(?:\s*[:|]\s*|\s+)(.+)$`);
const colorRe = /\s*\[(\w+)\]\s*$/;

const daysIn = (y: number, m: number) => new Date(Date.UTC(y, m, 0)).getUTCDate();
const start = (d: TLDate) => Date.UTC(d.y, Math.max(d.m, 1) - 1, Math.max(d.d, 1));
const end = (d: TLDate) => (d.prec === 1 ? Date.UTC(d.y, 11, 31) : d.prec === 2 ? Date.UTC(d.y, d.m - 1, daysIn(d.y, d.m)) : start(d));

/** Reads 2024, 2024-05, 2024-05-17, 17.5.2024 or 5.2024. */
export function parseDate(s: string): TLDate | undefined {
  s = s.trim();
  const n = (x: string) => (/^\d+$/.test(x) ? Number(x) : NaN);
  let d: TLDate;
  const dash = s.split("-"), dot = s.split(".");
  if (dash.length === 3) d = { y: n(dash[0]), m: n(dash[1]), d: n(dash[2]), prec: 3 };
  else if (dash.length === 2) d = { y: n(dash[0]), m: n(dash[1]), d: 0, prec: 2 };
  else if (dot.length === 3) d = { y: n(dot[2]), m: n(dot[1]), d: n(dot[0]), prec: 3 };
  else if (dot.length === 2) d = { y: n(dot[1]), m: n(dot[0]), d: 0, prec: 2 };
  else d = { y: n(s), m: 0, d: 0, prec: 1 };
  if ([d.y, d.m, d.d].some(Number.isNaN) || d.y < 1 || d.y > 9999 || (d.prec >= 2 && (d.m < 1 || d.m > 12))) return undefined;
  if (d.prec === 3 && (d.d < 1 || d.d > daysIn(d.y, d.m))) return undefined;
  return d;
}

export function parseTimeline(src: string): { model?: Timeline; problems: Problem[] } {
  const tl: Timeline = { title: "", layout: "vertical", group: "year", order: "asc", events: [], sources: [], only: "" };
  const problems: Problem[] = [];
  let cur: TLEvent | undefined;
  let started = false;
  const lines = src.replace(/\r\n/g, "\n").split("\n");
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].replace(/[ \t]+$/, "");
    const trim = line.trim();
    if (!trim || trim.startsWith("#")) continue;
    if (cur && /^[ \t]/.test(line)) {
      cur.text = cur.text ? `${cur.text}\n${trim}` : trim;
      continue;
    }
    if (!started) {
      const o = optionRe.exec(trim);
      if (o) {
        const v = o[2].trim().toLowerCase();
        if (o[1] === "title") tl.title = o[2].trim();
        else if (o[1] === "layout") {
          if (v !== "vertical" && v !== "horizontal") problems.push({ line: i + 1, key: "err_layout" });
          else tl.layout = v;
        } else if (o[1] === "group") {
          if (v !== "year" && v !== "month" && v !== "none") problems.push({ line: i + 1, key: "err_group" });
          else tl.group = v;
        } else if (o[1] === "only") {
          if (v !== "future" && v !== "past") problems.push({ line: i + 1, key: "err_only" });
          else tl.only = v;
        } else if (o[1] === "from") {
          const r = parseFrom(o[2].trim(), i + 1);
          if (r.problem) problems.push(r.problem);
          else tl.sources.push(...r.sources);
        } else if (v === "newest" || v === "desc") tl.order = "desc";
        else if (v !== "oldest" && v !== "asc") problems.push({ line: i + 1, key: "err_order" });
        continue;
      }
    }
    const m = eventRe.exec(trim);
    if (!m) {
      problems.push({ line: i + 1, key: "err_date_first" });
      cur = undefined;
      continue;
    }
    started = true;
    const from = parseDate(m[1]);
    if (!from) {
      problems.push({ line: i + 1, key: "err_date", params: { date: m[1] } });
      cur = undefined;
      continue;
    }
    const ev: TLEvent = { from, open: false, title: m[3], text: "", color: "", line: i + 1 };
    const to = (m[2] ?? "").toLowerCase();
    if (["today", "heute", "now", "jetzt"].includes(to)) ev.open = true;
    else if (to) {
      const d = parseDate(m[2]);
      if (!d) {
        problems.push({ line: i + 1, key: "err_date", params: { date: m[2] } });
        cur = undefined;
        continue;
      }
      if (end(d) < start(from)) {
        problems.push({ line: i + 1, key: "err_backwards" });
        cur = undefined;
        continue;
      }
      ev.to = d;
    }
    const c = colorRe.exec(ev.title);
    if (c && COLORS.includes(c[1].toLowerCase())) {
      ev.color = c[1].toLowerCase();
      ev.title = ev.title.slice(0, ev.title.length - c[0].length).trim();
    }
    if (tl.events.length >= MAX_EVENTS) {
      problems.push({ line: i + 1, key: "err_too_many", params: { max: MAX_EVENTS } });
      break;
    }
    tl.events.push(ev);
    cur = ev;
  }
  if (!tl.events.length && !tl.sources.length && !problems.length) problems.push({ line: 1, key: "err_empty" });
  if (problems.length) return { problems };
  sortEvents(tl);
  return { model: tl, problems: [] };
}

function sortEvents(tl: Timeline) {
  const sorted = tl.events.map((e, i) => ({ e, i })).sort((a, b) => (tl.order === "desc" ? start(b.e.from) - start(a.e.from) : start(a.e.from) - start(b.e.from)) || a.i - b.i);
  tl.events = sorted.map((x) => x.e);
}

/** Reads "contract [blue], device.warranty_until, contract.start .. contract.end [red]"; a colour belongs to the source it follows. */
export function parseFrom(s: string, line: number): { sources: TLSource[]; problem?: Problem } {
  const sources: TLSource[] = [];
  for (let part of s.split(",")) {
    part = part.trim();
    let color = "";
    const c = colorRe.exec(part);
    if (c && COLORS.includes(c[1].toLowerCase())) {
      color = c[1].toLowerCase();
      part = part.slice(0, part.length - c[0].length).trim();
    }
    if (!part) continue;
    const [a, b] = part.split("..");
    const first = a.trim().split(".");
    if (first.length > 2 || !identRe.test(first[0].toLowerCase())) return { sources: [], problem: { line, key: "err_from", params: { part } } };
    const src: TLSource = { kind: first[0].toLowerCase(), attr: first[1] ?? "", end: "", color, line };
    if (b !== undefined) {
      const second = b.trim().split(".");
      if (!src.attr || second.length !== 2 || second[0].toLowerCase() !== src.kind || !second[1]) return { sources: [], problem: { line, key: "err_range" } };
      src.end = second[1];
    }
    sources.push(src);
  }
  if (!sources.length) return { sources: [], problem: { line, key: "err_from", params: { part: s } } };
  return { sources };
}

/** An attribute value as a date: an ISO date or month, optionally with a time. */
export function attrDate(v: unknown): TLDate | undefined {
  if (typeof v !== "string") return undefined;
  const m = isoRe.exec(v.trim());
  if (!m) return undefined;
  return parseDate(m[3] ? `${m[1]}-${m[2]}-${m[3]}` : `${m[1]}-${m[2]}`);
}

export const attrLabel = (a: string) => a.replace(/[_-]/g, " ").trim();

/** Adds the events of the from: lines (ADR-0105) and sorts again; follows Expand in backend/timeline.go. */
export function expandTimeline(tl: Timeline, entries: GraphEntry[], today = new Date()): Timeline {
  const out: Timeline = { ...tl, events: [...tl.events] };
  const day = Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate());
  const keep = (d: TLDate, to?: TLDate) => (out.only === "future" ? end(to ?? d) >= day : out.only === "past" ? start(d) < day : true);
  const seen = new Set<string>();
  for (const src of out.sources) {
    for (const en of entries) {
      if (en.kind.toLowerCase() !== src.kind) continue;
      const attrs = src.attr ? [src.attr] : Object.keys(en.attrs ?? {}).sort();
      for (const a of attrs) {
        const d = attrDate(en.attrs?.[a]);
        if (!d) continue;
        let key = `${en.slug}\u0000${a}`;
        const ev: TLEvent = { from: d, open: false, title: `${en.name} – ${attrLabel(a)}`, text: "", color: src.color, line: src.line, entry: en.slug };
        if (src.end) {
          const to = attrDate(en.attrs?.[src.end]);
          if (to && end(to) >= start(d)) {
            ev.to = to;
            ev.title = en.name;
            key += `\u0000${src.end}`;
          }
        }
        if (seen.has(key) || !keep(ev.from, ev.to)) continue;
        seen.add(key);
        if (out.events.length < MAX_EVENTS) out.events.push(ev);
      }
    }
  }
  sortEvents(out);
  return out;
}

const MONTHS = {
  en: ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"],
  de: ["Jan.", "Feb.", "März", "Apr.", "Mai", "Juni", "Juli", "Aug.", "Sep.", "Okt.", "Nov.", "Dez."],
};

export function formatDate(d: TLDate, locale: string): string {
  const l = locale.toLowerCase().startsWith("de") ? "de" : "en";
  if (d.prec === 1) return String(d.y);
  if (d.prec === 2) return `${MONTHS[l][d.m - 1]} ${d.y}`;
  return l === "de" ? `${d.d}. ${MONTHS[l][d.m - 1]} ${d.y}` : `${d.d} ${MONTHS[l][d.m - 1]} ${d.y}`;
}

export function when(e: TLEvent, locale: string): string {
  const s = formatDate(e.from, locale);
  if (e.open) return `${s} – ${locale.toLowerCase().startsWith("de") ? "heute" : "today"}`;
  return e.to ? `${s} – ${formatDate(e.to, locale)}` : s;
}

export function groupKey(tl: Timeline, e: TLEvent, locale: string): string {
  if (tl.group === "year") return String(e.from.y);
  if (tl.group === "month") return e.from.prec === 1 ? String(e.from.y) : formatDate({ y: e.from.y, m: e.from.m, d: 0, prec: 2 }, locale);
  return "";
}

const TEXTS = {
  de: {
    label: "Zeitstrahl",
    err_empty: "Der Zeitstrahl hat keine Ereignisse.",
    err_date_first: "Ein Ereignis beginnt mit einem Datum (2024, 2024-05, 2024-05-17 oder 17.5.2024).",
    err_date: "Unbekanntes Datum {date}.",
    err_backwards: "Das Ende liegt vor dem Anfang.",
    err_layout: "layout ist vertical oder horizontal.",
    err_group: "group ist year, month oder none.",
    err_order: "order ist oldest oder newest.",
    err_too_many: "Höchstens {max} Ereignisse.",
    err_only: "only ist future oder past.",
    err_from: "from nimmt Arten (contract), Felder (contract.cancel_by) oder Zeiträume (contract.start .. contract.end), nicht {part}.",
    err_range: "Ein Zeitraum nimmt zwei Felder derselben Art: contract.start .. contract.end.",
    no_dates: "Keine Daten im Wissensgraphen gefunden.",
    line: "Zeile {n}",
  },
  en: {
    label: "Timeline",
    err_empty: "The timeline has no events.",
    err_date_first: "An event starts with a date (2024, 2024-05, 2024-05-17 or 17.5.2024).",
    err_date: "Unknown date {date}.",
    err_backwards: "The end is before the start.",
    err_layout: "layout is vertical or horizontal.",
    err_group: "group is year, month or none.",
    err_order: "order is oldest or newest.",
    err_too_many: "At most {max} events.",
    err_only: "only is future or past.",
    err_from: "from takes kinds (contract), attributes (contract.cancel_by) or ranges (contract.start .. contract.end), not {part}.",
    err_range: "A range takes two attributes of the same kind: contract.start .. contract.end.",
    no_dates: "No dates found in the knowledge graph.",
    line: "Line {n}",
  },
};
type TextKey = keyof typeof TEXTS.en;

class TimelineView extends PhxElement {
  static properties = {
    source: { attribute: false },
    svg: { attribute: false },
    project: { attribute: false },
    board: { type: Boolean, reflect: true },
  };
  static styles = css`
    :host { display: block; }
    .blk { border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.5); background: var(--surface); padding: 14px 16px; color: var(--fg); font-family: var(--font-body, system-ui, sans-serif); font-size: 14px; }
    :host([board]) { height: 100%; }
    :host([board]) .blk { border: 0; border-radius: 0; height: 100%; box-sizing: border-box; overflow: auto; }
    h3 { margin: 0 0 10px; font-size: 16px; }
    .svg { overflow-x: auto; }
    .svg svg { max-width: none; }
    ol { list-style: none; margin: 0; padding: 0 0 0 26px; position: relative; }
    ol::before { content: ""; position: absolute; left: 8px; top: 6px; bottom: 6px; width: 2px; background: var(--line); }
    li.group { margin: 4px 0 10px -26px; }
    li.group span { display: inline-block; padding: 2px 12px; border-radius: 999px; background: var(--surface2); border: 1px solid var(--line); font-weight: 600; font-size: 12.5px; }
    li.ev { position: relative; margin-bottom: 14px; }
    li.ev::before { content: ""; position: absolute; left: -23px; top: 4px; width: 12px; height: 12px; border-radius: 50%; background: var(--dot); border: 2px solid var(--surface); }
    .when { color: var(--muted); font-size: 12.5px; }
    .title { font-weight: 600; }
    .title a, .text a { color: inherit; text-decoration: underline; text-decoration-color: color-mix(in srgb, var(--accent) 55%, transparent); text-underline-offset: 3px; }
    @media (hover: hover) and (pointer: fine) { .title a:hover, .text a:hover { color: var(--accent); } }
    .title :is(p), .text :is(p) { margin: 0; }
    .text { margin-top: 2px; }
    .text :last-child { margin-bottom: 0; }
    .muted { color: var(--muted); font-size: 12.5px; }
  `;
  declare source: string;
  declare svg: string;
  declare project: string;
  declare board: boolean;
  private parsed: ReturnType<typeof parseTimeline> = { problems: [] };
  /** Entries of the project for from: lines (ADR-0105); undefined while loading. */
  private entries?: GraphEntry[];
  private stopLive?: () => void;
  private shownSvg?: string;

  constructor() {
    super();
    this.source = "";
    this.svg = "";
    this.project = "";
    this.board = false;
  }

  connectedCallback() {
    super.connectedCallback();
    const host = (this.getRootNode() as ShadowRoot).host;
    this.board = !!host?.hasAttribute("data-board");
  }

  private locale(): string {
    try {
      return this.sdk?.ui.locale() ?? "en";
    } catch {
      return "en";
    }
  }

  private t(key: TextKey, params: Record<string, string | number> = {}): string {
    const table = this.locale().toLowerCase().startsWith("de") ? TEXTS.de : TEXTS.en;
    return table[key].replace(/\{(\w+)\}/g, (_, k: string) => String(params[k] ?? `{${k}}`));
  }

  /** Markdown with the project's links and mentions, as HTML sanitized by the host. */
  private md(s: string): string {
    try {
      return this.sdk.ui.markdown(s);
    } catch {
      return s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);
    }
  }

  willUpdate(changed: Map<PropertyKey, unknown>) {
    if (changed.has("source")) {
      this.parsed = parseTimeline(this.source);
      if (this.parsed.model?.sources.length && !this.entries) void this.loadEntries();
    }
  }

  private async loadEntries() {
    try {
      const all = await this.sdk.graph.all();
      this.entries = all.entities.map((e) => ({ kind: e.kind, slug: e.slug, name: e.name, attrs: (e.attrs ?? {}) as Record<string, unknown> }));
      // Dates change in the graph: draw again when the project changes.
      this.stopLive ??= this.sdk.live?.onChange(() => void this.loadEntries());
    } catch {
      this.entries = [];
    }
    this.requestUpdate();
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    this.stopLive?.();
    this.stopLive = undefined;
  }

  updated() {
    const box = this.renderRoot.querySelector(".svg");
    if (box && this.shownSvg !== this.svg) {
      box.innerHTML = this.svg; // the host's cleaned picture
      this.shownSvg = this.svg;
    }
  }

  render() {
    let tl = this.parsed.model;
    const problem = this.parsed.problems[0];
    if (tl?.sources.length) {
      if (!this.entries) return html`<div class="blk"><p class="muted">…</p></div>`;
      tl = expandTimeline(tl, this.entries);
      if (!tl.events.length) return html`<div class="blk">${tl.title ? html`<h3>${tl.title}</h3>` : ""}<p class="muted">${this.t("no_dates")}</p></div>`;
    }
    if (!tl) {
      return html`<div class="blk">${this.svg ? html`<div class="svg"></div>` : problem
        ? html`<p class="muted" role="alert">${this.t("line", { n: problem.line })}: ${this.t(problem.key, problem.params)}</p>` : ""}</div>`;
    }
    if (tl.layout === "horizontal") {
      return html`<div class="blk"><div class="svg" role="img" aria-label=${tl.title || this.t("label")}></div></div>`;
    }
    const loc = this.locale();
    let group = "\u0000";
    const items = [];
    for (const e of tl.events) {
      const g = groupKey(tl, e, loc);
      if (g && g !== group) {
        group = g;
        items.push(html`<li class="group"><span>${g}</span></li>`);
      }
      items.push(html`<li class="ev" style="--dot:var(--tc-${e.color || "blue"})">
        <div class="when">${when(e, loc)}</div>
        ${e.entry
          ? html`<div class="title"><a href="/p/${this.project}/e/${encodeURIComponent(e.entry)}">${e.title}</a></div>`
          : html`<div class="title" .innerHTML=${this.md(e.title)}></div>`}
        ${e.text ? html`<div class="text" .innerHTML=${this.md(e.text)}></div>` : ""}
      </li>`);
    }
    return html`<div class="blk">
      ${tl.title ? html`<h3>${tl.title}</h3>` : ""}
      <ol aria-label=${tl.title || this.t("label")}>${items}</ol>
    </div>`;
  }
}

export default definePlugin({
  elements: { "phx-timeline": TimelineView },
  blocks: [{ id: "timeline", element: "phx-timeline", icon: "milestone" }],
});

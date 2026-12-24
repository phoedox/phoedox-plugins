import { css, html, nothing, PhxElement } from "@phoedox/sdk";
import { fill, tr, type Texts } from "./texts";
import type { FamilyMap } from "./family-map";
import { mapSvg, TILES, type MapData } from "./origin-map";
import { defaultOpts, fitSheet, MARGIN, MIN_PT, PAPERS, paperFor, posterSvg, type DateMode, type Orient, type Paper, type PrintOpts, splitSides, sideParents, type Flow, type Split } from "./print";
import {
  boxLines, expandable, H, handleBranch, handleLabel, handleRect, linkPath, neighbour, readSpec, relDash, relPillWidth, specText, toggleLists, W,
  type Box, type Chart, type Link, type Rel, type Side, type Spec, type Toggles, type View,
} from "./tree-model";

interface Item { label?: string; text: string; slug?: string; note?: string; rel?: Rel }
interface Card { slug: string; name: string; life?: string; parents: Item[]; partners: Item[]; children: Item[]; siblings: Item[] }
interface Found { slug: string; name: string; born?: string; life?: string; place?: string }
/** A step of the path: whose tree, with which branches opened or closed. */
interface Step { root: string; name: string; toggles: Toggles }
type Pt = { x: number; y: number };

const esc = (s: unknown) => String(s ?? "").replace(/[&<>"']/g, (m) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[m]!);
const NS = "http://www.w3.org/2000/svg";
const ease = (t: number) => 1 - Math.pow(1 - t, 3);
/** "Expand all" stops once the tree holds this many people. */
const MAX_ALL = 1500;

/**
 * The ```familytree block (ADR-0114): a canvas to move and zoom, the family
 * view with single branches to open and close, a path of visited people,
 * search, a side panel and an overview map. The backend lays out the chart
 * (genealogy.chart); the person clicked keeps their place while the tree
 * rearranges around them. Until the chart arrives (and for readers outside
 * the project) the server's picture shows.
 */
export class FamilyTree extends PhxElement {
  static properties = {
    source: { attribute: false }, svg: { attribute: false }, project: { attribute: false }, compact: { type: Boolean },
    chart: { state: true }, sel: { state: true }, hits: { state: true }, full: { state: true }, card: { state: true },
    printing: { state: true }, pchart: { state: true }, pmap: { state: true },
  };
  static styles = css`
    :host { display: block; --ft-h: clamp(340px, 64vh, 760px); }
    :host([compact]) { --ft-h: clamp(300px, 52vh, 560px); }
    /* On a whiteboard the host gives the block its size: fill all of it. */
    :host([fill]) { height: 100%; }
    :host([fill]) .wrap { height: 100%; }
    :host([fill]) .stage, :host([fill]) .mapbox { height: auto; flex: 1; min-height: 0; }
    .mapbox { position: relative; height: var(--ft-h); }
    .full .mapbox, :host(:fullscreen) .mapbox { height: auto; flex: 1; }
    .mapbox phx-familymap { position: absolute; inset: 0; }
    .wrap { display: flex; flex-direction: column; border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.5); overflow: hidden; background: var(--bg, var(--surface)); }
    .wrap.full { position: fixed; inset: 0; z-index: 1000; border-radius: 0; border: 0; }
    :host(:fullscreen) .wrap { height: 100vh; border-radius: 0; border: 0; }
    .title { padding: 10px 14px 0; font-weight: 600; font-size: 15px; background: var(--surface); }
    .side { display: flex; gap: 8px; align-items: center; padding: 8px 14px 0; font-size: 13px; color: var(--muted); background: var(--surface); }
    .side button { padding: 2px 8px; font-size: 13px; border: 1px solid var(--line); background: var(--surface); color: var(--fg); border-radius: calc(var(--radius, 8px) * 0.875); }
    .bar { display: flex; flex-wrap: wrap; gap: 8px 10px; align-items: center; justify-content: space-between; padding: 8px 10px; border-bottom: 1px solid var(--line); background: var(--surface); font-size: 13px; }
    .crumbs { display: flex; align-items: center; gap: 2px; min-width: 0; flex: 1 1 260px; }
    .crumbs ol { display: flex; align-items: center; gap: 2px; list-style: none; margin: 0; padding: 0; min-width: 0; overflow: hidden; }
    .crumbs li { display: flex; align-items: center; min-width: 0; color: var(--muted); }
    .crumbs li button { border: 0; background: transparent; padding: 4px 6px; border-radius: calc(var(--radius, 8px) * 0.75); color: var(--muted); white-space: nowrap; max-width: 150px; overflow: hidden; text-overflow: ellipsis; font: inherit; cursor: pointer; }
    .crumbs li:last-child button { color: var(--fg); font-weight: 600; }
    .tools { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
    button { font: inherit; color: inherit; cursor: pointer; }
    .ib { display: inline-grid; place-items: center; width: 30px; height: 30px; padding: 0; border: 1px solid transparent; border-radius: var(--radius, 8px); background: transparent; color: var(--fg); transition: background-color .15s ease; }
    .ib[disabled] { opacity: .4; cursor: default; }
    .btn { display: inline-flex; align-items: center; gap: 6px; border: 1px solid var(--line); background: var(--surface); padding: 5px 10px; border-radius: var(--radius, 8px); transition: background-color .15s ease; }
    @media (hover: hover) and (pointer: fine) {
      .ib:not([disabled]):hover, .btn:hover, .crumbs li button:hover { background: var(--surface2, var(--line)); }
    }
    .seg { display: inline-flex; background: var(--surface2, var(--bg)); border-radius: calc(var(--radius, 8px) * 1.125); padding: 2px; gap: 2px; }
    .seg button { border: 0; background: transparent; padding: 4px 10px; border-radius: calc(var(--radius, 8px) * 0.875); color: var(--muted); }
    .seg button[aria-pressed="true"] { background: var(--surface); color: var(--fg); font-weight: 600; box-shadow: 0 1px 2px color-mix(in srgb, var(--shade, #000) 12%, transparent); }
    .gens { display: inline-flex; align-items: center; gap: 4px; color: var(--muted); }
    .gens button { width: 26px; height: 26px; border: 1px solid var(--line); background: var(--surface); border-radius: calc(var(--radius, 8px) * 0.875); display: grid; place-items: center; padding: 0; }
    .gens button[disabled] { opacity: .4; cursor: default; }
    .gens b { color: var(--fg); min-width: 12px; text-align: center; font-variant-numeric: tabular-nums; }
    .search { position: relative; }
    .search input { width: 200px; padding: 5px 9px 5px 28px; border: 1px solid var(--line); border-radius: var(--radius, 8px); background: var(--bg, var(--surface)); color: var(--fg); font: inherit; }
    .search .si { position: absolute; left: 8px; top: 50%; translate: 0 -50%; color: var(--muted); display: flex; pointer-events: none; }
    .hits { position: absolute; top: calc(100% + 4px); left: 0; width: 300px; max-height: 320px; overflow: auto; margin: 0; padding: 4px; list-style: none; background: var(--surface); border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.25); box-shadow: 0 10px 30px color-mix(in srgb, var(--shade, #000) 18%, transparent); z-index: 20; }
    .hits li { display: flex; justify-content: space-between; gap: 10px; padding: 6px 8px; border-radius: calc(var(--radius, 8px) * 0.875); cursor: pointer; }
    .hits li[aria-selected="true"] { background: var(--surface2, var(--bg)); }
    .hits small { color: var(--muted); white-space: nowrap; }
    .hits .in { color: var(--accent); font-weight: 600; }
    .stage { position: relative; height: var(--ft-h); overflow: hidden; touch-action: none; cursor: grab; outline: none;
      background: radial-gradient(circle, color-mix(in srgb, var(--line) 70%, transparent) 1px, transparent 1.2px) 0 0 / 22px 22px; }
    .full .stage, :host(:fullscreen) .stage { height: auto; flex: 1; }
    .stage.drag { cursor: grabbing; }
    svg.tree { width: 100%; height: 100%; display: block; font-family: var(--font-body, system-ui, sans-serif); }
    g.n { cursor: pointer; }
    g.n .box { fill: var(--surface); stroke: var(--line); stroke-width: 1; rx: calc(var(--radius, 8px) * 1.125); }
    g.n .st { fill: var(--line); }
    g.n.male .st { fill: var(--tc-blue); }
    g.n.female .st { fill: var(--tc-pink); }
    g.n.root .box { stroke: var(--accent); stroke-width: 2.5; }
    g.n.sel .box { stroke: var(--fg); stroke-width: 2; }
    g.n.hit .box { fill: var(--accent-soft, var(--surface2)); }
    g.n.anon { cursor: default; }
    g.n:focus { outline: none; }
    g.n:focus-visible .box { stroke: var(--accent); stroke-width: 3; }
    g.n .nm { font-size: 12.5px; font-weight: 600; fill: var(--fg); }
    g.n .sub { font-size: 11.5px; fill: var(--muted); }
    g.n .half { font-size: 10px; font-weight: 700; fill: var(--muted); }
    g.h rect { fill: var(--surface); stroke: var(--line); }
    g.h text { font-size: 10.5px; font-weight: 700; fill: var(--muted); }
    g.h.open rect { fill: var(--surface2, var(--bg)); }
    @media (hover: hover) and (pointer: fine) {
      g.n:hover .box { stroke: var(--muted); }
      g.n.root:hover .box { stroke: var(--accent); }
      g.h:hover rect { stroke: var(--accent); }
      g.h:hover text { fill: var(--accent); }
    }
    .lk { fill: none; stroke: var(--muted); stroke-opacity: .55; stroke-width: 1.4; }
    .lk.p.end { stroke-dasharray: 3 3; }
    .lk.s { stroke-dasharray: 1 3; }
    /* Children not by birth: drawn over the others, patterns as relDash(). */
    .lk.adopted, .lk.foster, .lk.step { stroke-opacity: .9; stroke-linecap: round; }
    .lk.adopted { stroke-dasharray: 6 4; }
    .lk.foster { stroke-dasharray: 0.5 4; }
    .lk.step { stroke-dasharray: 8 3 1 3; }
    g.n .rel rect { fill: var(--surface); stroke: var(--muted); }
    g.n .rel text { font-size: 9.5px; font-weight: 600; fill: var(--muted); }
    .panel small.rel { color: var(--muted); }
    .zoom { position: absolute; right: 10px; bottom: 10px; display: grid; gap: 2px; background: var(--surface); border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.25); padding: 3px; box-shadow: 0 2px 8px color-mix(in srgb, var(--shade, #000) 8%, transparent); }
    .zoom .pct { font-size: 11px; color: var(--muted); text-align: center; font-variant-numeric: tabular-nums; }
    .mini { position: absolute; left: 10px; bottom: 10px; width: 160px; height: 104px; border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.25); background: var(--surface); cursor: pointer; box-shadow: 0 2px 8px color-mix(in srgb, var(--shade, #000) 8%, transparent); }
    .hint { position: absolute; left: 50%; bottom: 8px; translate: -50% 0; margin: 0; font-size: 11.5px; color: var(--muted); background: color-mix(in srgb, var(--surface) 85%, transparent); padding: 2px 10px; border-radius: 99px; pointer-events: none; white-space: nowrap; }
    .panel { position: absolute; top: 10px; right: 10px; width: 280px; max-height: calc(100% - 20px); overflow: auto; background: var(--surface); border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.5); box-shadow: 0 10px 30px color-mix(in srgb, var(--shade, #000) 14%, transparent); padding: 12px 14px; z-index: 6; font-size: 13.5px;
      animation: pop .18s cubic-bezier(0.23, 1, 0.32, 1); }
    .panel h3 { font-size: 15px; margin: 0 28px 2px 0; }
    .panel .life { color: var(--muted); margin: 0 0 8px; }
    .panel .x { position: absolute; top: 6px; right: 6px; }
    .panel .acts { display: flex; flex-wrap: wrap; gap: 6px; margin: 4px 0 8px; }
    .panel h4 { font-size: 11px; text-transform: uppercase; letter-spacing: .04em; color: var(--muted); margin: 10px 0 2px; }
    .panel ul { list-style: none; margin: 0; padding: 0; }
    .panel li button { border: 0; background: transparent; padding: 3px 6px; margin-left: -6px; border-radius: calc(var(--radius, 8px) * 0.75); text-align: left; }
    .panel li small { color: var(--muted); }
    @media (hover: hover) and (pointer: fine) { .panel li button:hover { background: var(--surface2, var(--bg)); } }
    .pic { overflow: auto; max-height: 70vh; }
    .pic svg { display: block; }
    @keyframes pop { from { opacity: 0; transform: translateY(-4px) scale(.98); } }
    @media (max-width: 700px) {
      .search, .search input { width: 100%; } .search { flex: 1 1 100%; } .hits { width: 100%; } .tools { width: 100%; }
      .mini, .hint { display: none; }
      .panel { left: 8px; right: 8px; top: auto; bottom: 8px; width: auto; max-height: 55%; }
      .zoom { grid-auto-flow: column; } .zoom [data-z=in], .zoom [data-z=out], .zoom .pct { display: none; }
      .gens { font-size: 0; } .gens b { font-size: 13px; } .seg button { padding: 4px 8px; }
    }
    @media (prefers-reduced-motion: reduce) { .panel { animation: none; } }
    .pr { position: fixed; inset: 0; z-index: 1001; display: grid; place-items: center; padding: 16px; background: color-mix(in srgb, var(--shade, #000) 45%, transparent); }
    .pr .dlg { width: min(1100px, 100%); max-height: 100%; display: flex; flex-direction: column; background: var(--surface); border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.75); box-shadow: 0 20px 60px color-mix(in srgb, var(--shade, #000) 30%, transparent); overflow: hidden; font-size: 13.5px; }
    .pr header { display: flex; align-items: center; justify-content: space-between; padding: 10px 12px 10px 16px; border-bottom: 1px solid var(--line); }
    .pr h3 { margin: 0; font-size: 15px; }
    .pr .body { display: grid; grid-template-columns: 300px 1fr; min-height: 0; flex: 1; overflow: auto; }
    .pr form { padding: 12px 16px; display: grid; gap: 12px; align-content: start; border-right: 1px solid var(--line); }
    .pr fieldset { border: 0; margin: 0; padding: 0; display: grid; gap: 6px; }
    .pr legend { font-size: 11px; text-transform: uppercase; letter-spacing: .04em; color: var(--muted); padding: 0; margin-bottom: 6px; }
    .pr label.ck { display: flex; align-items: center; gap: 8px; }
    .pr input[type=text], .pr select { width: 100%; box-sizing: border-box; padding: 5px 8px; border: 1px solid var(--line); border-radius: var(--radius, 8px); background: var(--bg, var(--surface)); color: var(--fg); font: inherit; }
    .pr .seg { display: flex; flex-wrap: wrap; width: 100%; box-sizing: border-box; }
    .pr .seg button { flex: 1 1 auto; padding: 4px 6px; white-space: nowrap; }
    .pr .view { padding: 16px; display: grid; place-items: center; background: var(--surface2, var(--bg)); min-height: 320px; }
    .pr .view.two { display: flex; gap: 16px; justify-content: center; align-items: center; }
    .pr .view.two .page { flex: 1 1 0; }
    .pr .page { background: #fff; box-shadow: 0 2px 12px color-mix(in srgb, var(--shade, #000) 25%, transparent); width: 100%; box-sizing: border-box; }
    .pr .page > div, .pr .page svg { width: 100%; height: 100%; display: block; }
    .pr .loading { color: var(--muted); }
    .pr footer { display: flex; flex-wrap: wrap; gap: 8px 12px; align-items: center; justify-content: space-between; padding: 10px 16px; border-top: 1px solid var(--line); }
    .pr footer .info { color: var(--muted); flex: 1 1 320px; }
    .pr footer .info .warn { color: var(--danger, var(--fg)); font-weight: 600; }
    .pr .btn.primary { background: var(--accent); border-color: var(--accent); color: var(--on-color, #fff); }
    @media (max-width: 760px) { .pr .body { grid-template-columns: 1fr; } .pr form { border-right: 0; border-bottom: 1px solid var(--line); } }
  `;

  declare source: string;
  declare svg: string;
  declare project: string;
  declare compact: boolean;
  declare chart: Chart | null;
  declare sel: string | null;
  declare hits: Found[] | null;
  declare full: boolean;
  declare card: Card | null;
  declare printing: boolean;
  declare pchart: Chart | null;
  declare pmap: MapData | null;
  private popts: PrintOpts | null = null;
  /** The tile background the map shows on screen ("simple" when none). */
  private pbg: "simple" | "osm" | "otm" = "simple";

  private view: View = "ancestors";
  private gens = 4;
  private heading = "";
  /** Only one parent's side of the block's start person (ADR-0127). */
  private side: Side = "";
  private hist: Step[] = [];
  private seq = 0;
  private expanding = false;
  private cam = { x: 0, y: 0, k: 0.85 };
  private shown = new Map<string, Pt>();
  private els = new Map<string, SVGGElement>();
  private world: SVGGElement | null = null;
  private pending: { chart: Chart; anchor?: string } | null = null;
  private hitIdx = 0;
  private findSeq = 0;
  private findTimer = 0;
  private tween = 0;
  private camTween = 0;
  private miniQueued = false;
  private ptrs = new Map<number, Pt>();
  private dragging: { x: number; y: number; cx: number; cy: number; moved: boolean; target: EventTarget | null } | null = null;
  private pinch: { d: number; k: number } | null = null;
  private reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
  private cards = new Map<string, Card>();

  constructor() {
    super();
    this.source = "";
    this.svg = "";
    this.project = "";
    this.compact = false;
    this.chart = null;
    this.sel = null;
    this.hits = null;
    this.full = false;
    this.card = null;
    this.printing = false;
    this.pchart = null;
    this.pmap = null;
  }

  private get t(): Texts { return tr(this.sdk); }
  private get cur(): Step { return this.hist[this.hist.length - 1]; }
  private $<T extends Element>(s: string) { return this.renderRoot.querySelector(s) as T | null; }

  connectedCallback() {
    super.connectedCallback();
    document.addEventListener("fullscreenchange", this.onFull);
    // "canvas": the element pans and zooms by itself, so the page's enlarged
    // view gives it the whole dialog instead of scaling it. "fill": the host
    // (a whiteboard, that dialog) sets the size, the tree takes all of it.
    this.setAttribute("canvas", "");
    const host = (this.getRootNode() as ShadowRoot).host;
    this.toggleAttribute("fill", !!host?.hasAttribute("data-board"));
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    document.removeEventListener("fullscreenchange", this.onFull);
    cancelAnimationFrame(this.tween);
    cancelAnimationFrame(this.camTween);
  }

  private onFull = () => {
    this.full = document.fullscreenElement === this;
    requestAnimationFrame(() => this.mini());
  };

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has("source")) {
      const s = readSpec(this.source);
      this.view = s.view;
      this.gens = s.gens;
      this.heading = s.title;
      this.side = s.side ?? "";
      this.hist = s.root ? [{ root: s.root, name: s.root, toggles: s.toggles }] : [];
      this.chart = null;
      this.els.clear();
      void this.load();
    }
  }

  /** Asks the backend for the chart of the current step; anchor keeps its place. */
  private async load(anchor?: string) {
    if (!this.hist.length || !this.sdk) return;
    const n = ++this.seq;
    const { open, closed } = toggleLists(this.cur.toggles);
    try {
      const ch = await this.sdk.tool<Chart>("genealogy.chart", { person: this.cur.root, view: this.view, generations: this.gens, open, closed, side: this.sideNow(), lang: this.sdk.ui.locale() });
      if (n !== this.seq || ch.missing) return;
      const root = ch.boxes.find((b) => b.root);
      if (root) this.cur.name = root.name;
      this.pending = { chart: ch, anchor };
      this.chart = ch;
      this.requestUpdate();
    } catch {
      /* readers outside the project keep the server's picture */
    }
  }

  updated() {
    const w = this.$<SVGGElement>("g.world");
    // The map view has no stage: the next tree starts afresh.
    if (!w) this.world = null;
    if (w && w !== this.world) {
      this.world = w;
      this.els.clear();
      this.shown.clear();
    }
    if (this.pending && this.world) {
      const { chart, anchor } = this.pending;
      this.pending = null;
      const first = this.shown.size === 0;
      this.relayout(chart, anchor);
      if (first) this.startCam();
    }
  }

  /* --------------------------------------------------------------- drawing */

  private nodeHTML(b: Box) {
    const t = this.t;
    const lines = boxLines(b);
    const hs = (b.handles ?? []).map((h) => {
      const r = handleRect(h, b.side);
      const first = b.name.split(" ")[0];
      const title = h.act === "tree" ? fill(t.show_tree, { name: first })
        : h.act === "up" ? (h.open ? t.hide_parents : t.show_parents)
        : h.act === "sibs" ? (h.open ? t.hide_siblings : fill(t.show_siblings, { n: h.n ?? 0 }))
        : h.open ? t.hide_children : fill(t.show_children, { n: h.n ?? 0 });
      return `<g class="h ${h.open ? "open" : ""}" data-act="${h.act}" role="button" aria-label="${esc(title)}"><title>${esc(title)}</title>
        <rect x="${r.x}" y="${r.y}" width="${r.w}" height="16" rx="8"/><text x="${r.x + r.w / 2}" y="${r.y + 11.5}" text-anchor="middle">${esc(handleLabel(h))}</text></g>`;
    }).join("");
    return `<rect class="box" width="${W}" height="${H}" rx="9"/><rect class="st" x="0" y="9" width="3.5" height="${H - 18}" rx="1.5"/>
      ${lines.map((l, i) => `<text class="${i ? "sub" : "nm"}" x="13" y="${21 + i * 16}">${esc(l)}</text>`).join("")}
      ${b.half ? `<text class="half" x="${W - 10}" y="17" text-anchor="end">½<title>${esc(t.half_sibling)}</title></text>` : ""}${this.relPill(b)}${hs}`;
  }

  /** Marker of an adopted, foster or step child, or of a step or foster sibling, on the top edge of the box. */
  private relPill(b: Box) {
    const t = this.t, sib = !b.rel && (b.sib === "step" || b.sib === "foster") ? b.sib : null;
    if (!b.rel && !sib) return "";
    const sx = b.sex === "male" ? 0 : b.sex === "female" ? 1 : 2;
    const label = b.rel ? t.rel_child[b.rel] : t.sib_label[sib!][sx], title = b.rel ? t.rel_title[b.rel] : t.sib_label[sib!][sx];
    const w = relPillWidth(label);
    return `<g class="rel"><title>${esc(title)}</title><rect x="${W - 10 - w}" y="-7" width="${w}" height="14" rx="7" stroke-dasharray="${relDash(b.rel ?? sib!)}"/>
      <text x="${W - 10 - w / 2}" y="3.5" text-anchor="middle">${esc(label)}</text></g>`;
  }

  /** Draws a new chart; the anchor (or the root) keeps its place and new people grow out of it. */
  private relayout(ch: Chart, anchor?: string) {
    const gNodes = this.$<SVGGElement>("g.nodes")!, gLinks = this.$<SVGGElement>("g.links")!;
    const old = new Map(this.shown);
    const hadOld = old.size > 0;
    const a = anchor && old.has(anchor) && ch.boxes.some((b) => b.id === anchor) ? anchor : old.size && ch.root && old.has(ch.root) ? ch.root : null;
    let ox = 0, oy = 0;
    if (a) {
      const nb = ch.boxes.find((b) => b.id === a)!;
      ox = old.get(a)!.x - nb.x;
      oy = old.get(a)!.y - nb.y;
    }
    const to = new Map<string, Pt>(), from = new Map<string, Pt>();
    const origin = a ? { x: old.get(a)!.x, y: old.get(a)!.y } : null;
    for (const b of ch.boxes) {
      let g = this.els.get(b.id);
      if (!g) {
        g = document.createElementNS(NS, "g") as SVGGElement;
        g.dataset.id = b.id;
        g.setAttribute("role", "treeitem");
        gNodes.appendChild(g);
        this.els.set(b.id, g);
        g.style.opacity = this.reduce || !hadOld ? "1" : "0";
      }
      g.setAttribute("tabindex", b.root ? "0" : "-1");
      g.setAttribute("class", `n ${b.sex ?? ""} ${b.root ? "root" : ""} ${b.anonymous ? "anon" : ""} ${this.sel === b.id ? "sel" : ""} ${this.hits?.some((h) => h.slug === b.slug) ? "hit" : ""}`);
      g.setAttribute("aria-label", [b.name, b.life, b.born, b.place].filter(Boolean).join(", "));
      g.innerHTML = this.nodeHTML(b);
      const p = { x: b.x + ox, y: b.y + oy };
      to.set(b.id, p);
      from.set(b.id, old.get(b.id) ?? origin ?? p);
    }
    // A children button between two partners must not sit under the partner's box.
    for (const b of ch.boxes) if (b.handles?.some((h) => h.dx)) gNodes.appendChild(this.els.get(b.id)!);
    const gone = [...this.els.keys()].filter((id) => !to.has(id));
    for (const id of gone) { from.set(id, old.get(id) ?? origin ?? { x: 0, y: 0 }); to.set(id, origin ?? old.get(id) ?? { x: 0, y: 0 }); }
    const links = ch.links;
    // A child not by birth: the stem stays solid (shared with siblings), the drop to them is styled.
    const segs = links.flatMap((l): { l: Link; part: "all" | "stem" | "drop" }[] => (l.t === "c" && l.k && !l.extra ? [{ l, part: "stem" }, { l, part: "drop" }] : [{ l, part: "all" }]));
    gLinks.innerHTML = segs.map((s) => `<path class="lk ${s.l.t === "p" ? (s.l.end ? "p end" : "p") : s.l.t === "s" ? `s ${s.l.k ?? ""}` : s.part === "drop" || s.l.extra ? s.l.k ?? "" : ""}"/>`).join("");
    const paths = [...gLinks.children];
    const step = (t: number) => {
      const e = ease(t), pos = new Map<string, Pt>();
      for (const [id, f] of from) {
        const d = to.get(id)!;
        const p = { x: f.x + (d.x - f.x) * e, y: f.y + (d.y - f.y) * e };
        pos.set(id, p);
        const g = this.els.get(id);
        if (!g) continue;
        g.setAttribute("transform", `translate(${p.x},${p.y})`);
        if (gone.includes(id)) g.style.opacity = String(1 - e);
        else if (g.style.opacity !== "1") g.style.opacity = String(Math.max(Number(g.style.opacity) || 0, e));
      }
      segs.forEach((s, i) => paths[i].setAttribute("d", linkPath(s.l, pos, s.part)));
      gLinks.style.opacity = t < 1 ? String(0.35 + 0.65 * e) : "1";
      this.shown = new Map([...pos].filter(([id]) => !gone.includes(id)));
      this.mini();
    };
    cancelAnimationFrame(this.tween);
    const done = () => { for (const id of gone) { this.els.get(id)?.remove(); this.els.delete(id); } step(1); };
    if (this.reduce || !hadOld) { done(); return; }
    const t0 = performance.now(), dur = 380;
    const frame = (now: number) => { const t = Math.min(1, (now - t0) / dur); step(t); if (t < 1) this.tween = requestAnimationFrame(frame); else done(); };
    this.tween = requestAnimationFrame(frame);
  }

  /* ---------------------------------------------------------------- camera */

  private stageRect() { return this.$<HTMLElement>(".stage")?.getBoundingClientRect() ?? new DOMRect(0, 0, 800, 500); }

  private applyCam() {
    this.world?.setAttribute("transform", `translate(${this.cam.x},${this.cam.y}) scale(${this.cam.k})`);
    const st = this.$<HTMLElement>(".stage");
    if (st) {
      st.style.backgroundPosition = `${this.cam.x}px ${this.cam.y}px`;
      st.style.backgroundSize = `${22 * this.cam.k}px ${22 * this.cam.k}px`;
    }
    const pct = this.$<HTMLElement>(".zoom .pct");
    if (pct) pct.textContent = `${Math.round(this.cam.k * 100)}%`;
    this.mini();
  }

  private camTo(c: { x: number; y: number; k: number }, ms = 320) {
    cancelAnimationFrame(this.camTween);
    if (this.reduce || ms <= 0) { this.cam = c; this.applyCam(); return; }
    const f = { ...this.cam }, t0 = performance.now();
    const fr = (now: number) => {
      const t = Math.min(1, (now - t0) / ms), e = ease(t);
      this.cam = { x: f.x + (c.x - f.x) * e, y: f.y + (c.y - f.y) * e, k: f.k + (c.k - f.k) * e };
      this.applyCam();
      if (t < 1) this.camTween = requestAnimationFrame(fr);
    };
    this.camTween = requestAnimationFrame(fr);
  }

  /** The first view: the root person a bit below the middle, at a readable size. */
  private startCam() {
    const r = this.stageRect(), root = this.chart?.boxes.find((b) => b.root);
    const p = root ? this.shown.get(root.id) : null;
    if (!p) return;
    // Everything when it stays readable, else the root person at a readable size.
    const fitK = Math.min(1, (r.width - 40) / (this.chart!.width || 1), (r.height - 40) / (this.chart!.height || 1));
    if (fitK >= 0.8) { this.fit(0); return; }
    const k = 0.85, b = this.bounds();
    // Vertically: the whole chart when it fits, else the root a bit below the middle.
    const y = (b.y1 - b.y0) * k <= r.height - 40 ? r.height / 2 - ((b.y0 + b.y1) / 2) * k
      : r.height * (this.view === "descendants" ? 0.3 : 0.6) - (p.y + H / 2) * k;
    this.cam = { k, x: r.width / 2 - (p.x + W / 2) * k, y };
    this.applyCam();
  }

  private bounds() {
    let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
    for (const p of this.shown.values()) { x0 = Math.min(x0, p.x); y0 = Math.min(y0, p.y - 12); x1 = Math.max(x1, p.x + W); y1 = Math.max(y1, p.y + H + 10); }
    return { x0, y0, x1, y1 };
  }

  private fit(ms?: number) {
    const b = this.bounds(), r = this.stageRect();
    if (!isFinite(b.x0)) return;
    const k = Math.max(0.15, Math.min(1, (r.width - 60) / (b.x1 - b.x0), (r.height - 60) / (b.y1 - b.y0)));
    this.camTo({ k, x: r.width / 2 - ((b.x0 + b.x1) / 2) * k, y: r.height / 2 - ((b.y0 + b.y1) / 2) * k }, ms);
  }

  private centerOn(id: string, k = this.cam.k, ms?: number) {
    const p = this.shown.get(id), r = this.stageRect();
    if (!p) return;
    this.camTo({ k, x: r.width / 2 - (p.x + W / 2) * k, y: r.height / 2 - (p.y + H / 2) * k }, ms);
  }

  private keepVisible(id: string) {
    const p = this.shown.get(id), r = this.stageRect();
    if (!p) return;
    const sx = this.cam.x + p.x * this.cam.k, sy = this.cam.y + p.y * this.cam.k, m = 30;
    if (sx < m || sy < m || sx + W * this.cam.k > r.width - m || sy + H * this.cam.k > r.height - m) this.centerOn(id);
  }

  private zoomAt(k: number, cx: number, cy: number) {
    k = Math.max(0.12, Math.min(2.2, k));
    const wx = (cx - this.cam.x) / this.cam.k, wy = (cy - this.cam.y) / this.cam.k;
    this.cam = { k, x: cx - wx * k, y: cy - wy * k };
    this.applyCam();
  }

  private zoomBy(f: number) {
    const r = this.stageRect(), c = { ...this.cam };
    this.zoomAt(this.cam.k * f, r.width / 2, r.height / 2);
    const n = { ...this.cam };
    this.cam = c;
    this.camTo(n, 180);
  }

  /* --------------------------------------------------------------- minimap */

  private mini() {
    if (this.miniQueued) return;
    this.miniQueued = true;
    requestAnimationFrame(() => {
      this.miniQueued = false;
      const c = this.$<HTMLCanvasElement>("canvas.mini");
      if (!c || !this.shown.size) return;
      const ctx = c.getContext("2d");
      if (!ctx) return;
      const MW = 160, MH = 104, dpr = devicePixelRatio || 1;
      if (c.width !== MW * dpr) { c.width = MW * dpr; c.height = MH * dpr; }
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, MW, MH);
      let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
      for (const p of this.shown.values()) { x0 = Math.min(x0, p.x); y0 = Math.min(y0, p.y); x1 = Math.max(x1, p.x + W); y1 = Math.max(y1, p.y + H); }
      const s = Math.min((MW - 16) / (x1 - x0), (MH - 16) / (y1 - y0)), ox = 8 + (MW - 16 - (x1 - x0) * s) / 2, oy = 8 + (MH - 16 - (y1 - y0) * s) / 2;
      const cs = getComputedStyle(this);
      const accent = cs.getPropertyValue("--accent") || "#e8621a", muted = cs.getPropertyValue("--muted") || "#888";
      const root = this.chart?.boxes.find((b) => b.root)?.id;
      const hit = new Set((this.hits ?? []).map((h) => h.slug));
      for (const [id, p] of this.shown) {
        const on = id === root || hit.has(id);
        ctx.fillStyle = on ? accent : muted;
        ctx.globalAlpha = on ? 1 : 0.45;
        ctx.fillRect(ox + (p.x - x0) * s, oy + (p.y - y0) * s, Math.max(2, W * s), Math.max(1.5, H * s));
      }
      ctx.globalAlpha = 1;
      const r = this.stageRect();
      ctx.save();
      ctx.beginPath();
      ctx.rect(2, 2, MW - 4, MH - 4);
      ctx.clip();
      ctx.strokeStyle = cs.getPropertyValue("--fg") || "#222";
      ctx.lineWidth = 1.2;
      ctx.strokeRect(ox + (-this.cam.x / this.cam.k - x0) * s, oy + (-this.cam.y / this.cam.k - y0) * s, (r.width / this.cam.k) * s, (r.height / this.cam.k) * s);
      ctx.restore();
      (c as HTMLCanvasElement & { _map?: unknown })._map = { x0, y0, s, ox, oy };
    });
  }

  private onMini = (e: PointerEvent) => {
    const c = e.currentTarget as HTMLCanvasElement & { _map?: { x0: number; y0: number; s: number; ox: number; oy: number } };
    e.stopPropagation();
    c.setPointerCapture(e.pointerId);
    const move = (ev: PointerEvent) => {
      const m = c._map;
      if (!m) return;
      const b = c.getBoundingClientRect(), r = this.stageRect();
      const wx = (ev.clientX - b.left - m.ox) / m.s + m.x0, wy = (ev.clientY - b.top - m.oy) / m.s + m.y0;
      this.cam = { ...this.cam, x: r.width / 2 - wx * this.cam.k, y: r.height / 2 - wy * this.cam.k };
      this.applyCam();
    };
    move(e);
    c.onpointermove = move;
    c.onpointerup = () => { c.onpointermove = null; };
  };

  /* --------------------------------------------------------------- actions */

  private toggle(b: Box, act: string) {
    const h = b.handles?.find((x) => x.act === act);
    const br = h && handleBranch(h);
    if (!h || !br || !b.slug) return;
    (this.cur.toggles[b.slug] ??= {})[br] = !h.open;
    void this.load(b.id);
  }

  /** Opens every closed branch, round after round, until nothing is closed
   * or the tree reaches MAX_ALL people; again collapses to the default. */
  private async expandAll() {
    if (!this.chart || this.expanding) return;
    if (this.allOpen()) { this.cur.toggles = {}; void this.load(this.cur.root).then(() => setTimeout(() => this.fit(), this.reduce ? 0 : 420)); return; }
    this.expanding = true;
    this.requestUpdate();
    const n = ++this.seq, tg = this.cur.toggles;
    let ch = this.chart, capped = false;
    try {
      for (let round = 0; round < 40; round++) {
        // Only within the chosen generations: three stay three.
        const todo = expandable(ch, this.gens);
        for (const [slug, br] of todo) (tg[slug] ??= {})[br] = true;
        if (!todo.length) break;
        if (ch.boxes.length >= MAX_ALL) { capped = true; break; }
        const { open, closed } = toggleLists(tg);
        ch = await this.sdk.tool<Chart>("genealogy.chart", { person: this.cur.root, view: this.view, generations: this.gens, open, closed, side: this.sideNow(), lang: this.sdk.ui.locale() });
        if (n !== this.seq) return;
      }
      if (capped) this.sdk.ui.toast(fill(this.t.too_many, { n: ch.boxes.length }));
      this.pending = { chart: ch, anchor: this.cur.root };
      this.chart = ch;
      // Show it all when that stays readable; else the person stays in place
      // and the overview map shows how far the tree reaches.
      setTimeout(() => {
        const b = this.bounds(), r = this.stageRect();
        if (Math.min((r.width - 60) / (b.x1 - b.x0), (r.height - 60) / (b.y1 - b.y0)) >= 0.5) this.fit();
      }, this.reduce ? 0 : 420);
    } catch {
      this.sdk.ui.toast(this.t.expand_failed, "error");
    } finally {
      this.expanding = false;
      this.requestUpdate();
    }
  }

  /** Branches were opened and none within the generations is closed any more. */
  private allOpen() {
    return Object.keys(this.cur.toggles).length > 0 && !!this.chart && expandable(this.chart, this.gens).length === 0;
  }

  private go(slug: string) {
    if (slug === this.cur.root) { if (this.view !== "map") this.centerOn(slug); return; }
    const b = this.chart?.boxes.find((x) => x.slug === slug);
    this.hist = [...this.hist, { root: slug, name: b?.name ?? slug, toggles: {} }];
    this.sel = slug;
    this.hits = null;
    void this.loadCard(slug);
    void this.load(slug).then(() => { if (this.view !== "map") setTimeout(() => this.keepVisible(slug), this.reduce ? 0 : 420); });
  }

  private back(to?: number) {
    if (this.hist.length < 2) return;
    const anchor = this.cur.root;
    this.hist = to !== undefined ? this.hist.slice(0, to + 1) : this.hist.slice(0, -1);
    this.sel = this.cur.root;
    void this.loadCard(this.cur.root);
    void this.load(this.shown.has(this.cur.root) ? this.cur.root : anchor).then(() => { if (this.view !== "map") setTimeout(() => this.keepVisible(this.cur.root), this.reduce ? 0 : 420); });
  }

  private setView(v: View, gens = this.gens) {
    this.view = v;
    this.gens = Math.min(8, Math.max(1, gens));
    // The map loads by itself; the tree comes back as it was left.
    if (v === "map") { this.requestUpdate(); return; }
    this.cur.toggles = {};
    this.requestUpdate();
    void this.load(this.cur.root).then(() => setTimeout(() => this.keepVisible(this.cur.root), 420));
  }

  private select(id: string | null) {
    this.sel = id;
    for (const [k, g] of this.els) g.classList.toggle("sel", k === id);
    if (id) void this.loadCard(id);
  }

  private async loadCard(slug: string) {
    this.card = this.cards.get(slug) ?? null;
    if (this.card) return;
    try {
      const c = await this.sdk.tool<Card>("genealogy.person", { person: slug, format: "json", lang: this.sdk.ui.locale() });
      this.cards.set(slug, c);
      if (this.sel === slug) this.card = c;
    } catch { /* the panel shows the box's data only */ }
  }

  private pick(slug: string) {
    this.hits = null;
    const q = this.$<HTMLInputElement>(".search input");
    if (q) q.value = "";
    for (const g of this.els.values()) g.classList.remove("hit");
    if (this.shown.has(slug) && this.view !== "map") {
      this.select(slug);
      this.centerOn(slug);
      this.els.get(slug)?.focus({ preventScroll: true });
    } else this.go(slug);
  }

  /** The side applies to the block's start person, not to people one moved to. */
  private sideNow(): Side {
    return this.side && this.hist.length === 1 ? this.side : "";
  }

  /** The view as the reader opened it, e.g. to keep it in a family tree document. */
  currentSpec(): Spec | null {
    if (!this.hist.length) return null;
    return { root: this.cur.root, view: this.view, gens: this.gens, title: this.heading, toggles: this.cur.toggles, side: this.sideNow() };
  }

  private async copyBlock() {
    const spec: Spec = { root: this.cur.root, view: this.view, gens: this.gens, title: this.heading, toggles: this.cur.toggles, side: this.sideNow() };
    try {
      await navigator.clipboard.writeText("```familytree\n" + specText(spec) + "\n```\n");
      this.sdk.ui.toast(this.t.copied);
    } catch {
      this.sdk.ui.toast(this.t.copy_failed, "error");
    }
  }

  private async toggleFull() {
    if (document.fullscreenElement === this) { await document.exitFullscreen(); return; }
    if (this.full) { this.full = false; requestAnimationFrame(() => this.mini()); return; }
    try { await this.requestFullscreen(); } catch { this.full = true; }
    requestAnimationFrame(() => this.mini());
  }

  /* ---------------------------------------------------------------- search */

  private onFind(e: InputEvent) {
    const q = (e.target as HTMLInputElement).value;
    clearTimeout(this.findTimer);
    if (!q.trim()) { this.hits = null; this.markHits(); return; }
    this.findTimer = window.setTimeout(async () => {
      const n = ++this.findSeq;
      try {
        const res = await this.sdk.tool<Found[]>("genealogy.find", { query: q, limit: 30, lang: this.sdk.ui.locale() });
        if (n !== this.findSeq) return;
        // People already shown first.
        this.hits = [...res].sort((a, b) => Number(this.shown.has(b.slug)) - Number(this.shown.has(a.slug)));
        this.hitIdx = 0;
        this.markHits();
      } catch { this.hits = []; }
    }, 160);
  }

  private markHits() {
    const set = new Set((this.hits ?? []).map((h) => h.slug));
    for (const [k, g] of this.els) g.classList.toggle("hit", set.has(k));
    this.mini();
  }

  private onFindKey(e: KeyboardEvent) {
    const hits = this.hits ?? [];
    if ((e.key === "ArrowDown" || e.key === "ArrowUp") && hits.length) {
      e.preventDefault();
      this.hitIdx = (this.hitIdx + (e.key === "ArrowDown" ? 1 : -1) + hits.length) % hits.length;
      this.requestUpdate();
    } else if (e.key === "Enter" && hits[this.hitIdx]) this.pick(hits[this.hitIdx].slug);
    else if (e.key === "Escape") { (e.target as HTMLInputElement).value = ""; this.hits = null; this.markHits(); }
  }

  /* ---------------------------------------------------------------- input */

  private boxOf(id: string) { return this.chart?.boxes.find((b) => b.id === id); }

  private onDown = (e: PointerEvent) => {
    if ((e.target as Element).closest(".zoom, .mini, .panel")) return;
    const st = e.currentTarget as HTMLElement;
    this.ptrs.set(e.pointerId, { x: e.clientX, y: e.clientY });
    st.setPointerCapture(e.pointerId);
    if (this.ptrs.size === 2) {
      const [a, b] = [...this.ptrs.values()];
      this.pinch = { d: Math.hypot(a.x - b.x, a.y - b.y), k: this.cam.k };
      this.dragging = null;
      return;
    }
    this.dragging = { x: e.clientX, y: e.clientY, cx: this.cam.x, cy: this.cam.y, moved: false, target: e.target };
  };

  private onMove = (e: PointerEvent) => {
    if (!this.ptrs.has(e.pointerId)) return;
    this.ptrs.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (this.pinch && this.ptrs.size === 2) {
      const [a, b] = [...this.ptrs.values()], r = this.stageRect();
      this.zoomAt(this.pinch.k * Math.hypot(a.x - b.x, a.y - b.y) / this.pinch.d, (a.x + b.x) / 2 - r.left, (a.y + b.y) / 2 - r.top);
      return;
    }
    const d = this.dragging;
    if (!d) return;
    const dx = e.clientX - d.x, dy = e.clientY - d.y;
    if (!d.moved && Math.hypot(dx, dy) < 5) return;
    d.moved = true;
    (e.currentTarget as HTMLElement).classList.add("drag");
    cancelAnimationFrame(this.camTween);
    this.cam = { ...this.cam, x: d.cx + dx, y: d.cy + dy };
    this.applyCam();
  };

  private onUp = (e: PointerEvent) => {
    this.ptrs.delete(e.pointerId);
    if (this.ptrs.size < 2) this.pinch = null;
    (e.currentTarget as HTMLElement).classList.remove("drag");
    const d = this.dragging;
    this.dragging = null;
    if (!d || d.moved || e.type !== "pointerup") return;
    const t = d.target as Element;
    const h = t.closest?.("g.h") as SVGGElement | null, n = t.closest?.("g.n") as SVGGElement | null;
    const b = n ? this.boxOf(n.dataset.id!) : undefined;
    if (b?.anonymous) return;
    if (h && b) { if (h.dataset.act === "tree") this.go(b.slug!); else this.toggle(b, h.dataset.act!); }
    else if (b) this.select(b.id);
    else if (this.sel) this.select(null);
  };

  private onDbl = (e: MouseEvent) => {
    const n = (e.target as Element).closest("g.n") as SVGGElement | null;
    const b = n && this.boxOf(n.dataset.id!);
    if (b && b.slug && !(e.target as Element).closest("g.h")) this.go(b.slug);
  };

  private onWheel = (e: WheelEvent) => {
    const r = this.stageRect();
    if (e.ctrlKey || e.metaKey) {
      e.preventDefault();
      // Gentle zoom: about 6 % per wheel notch; pinches on a trackpad stay smooth.
      const dy = e.deltaY * (e.deltaMode === 1 ? 33 : 1);
      this.zoomAt(this.cam.k * Math.exp(-Math.max(-0.06, Math.min(0.06, dy * 0.006))), e.clientX - r.left, e.clientY - r.top);
    } else if (this.full || document.fullscreenElement === this || this.hasAttribute("fill")) {
      // In full screen or a box of its own the wheel moves the tree; on a page it scrolls the page.
      e.preventDefault();
      cancelAnimationFrame(this.camTween);
      this.cam = { ...this.cam, x: this.cam.x - e.deltaX, y: this.cam.y - e.deltaY };
      this.applyCam();
    }
  };

  private onKey = (e: KeyboardEvent) => {
    const n = (e.target as Element).closest?.("g.n") as SVGGElement | null;
    if (e.key === "Escape" && this.full) { this.full = false; return; }
    if (!n || !this.chart) return;
    const id = n.dataset.id!, b = this.boxOf(id);
    if (!b) return;
    if (e.key === "Enter") { e.preventDefault(); if (b.slug) this.go(b.slug); return; }
    if (e.key === " ") { e.preventDefault(); if (!b.anonymous) this.select(id); return; }
    if (e.key === "Escape") { this.select(null); return; }
    if (!e.key.startsWith("Arrow")) return;
    e.preventDefault();
    let next = neighbour(this.chart.boxes, this.chart.links, id, e.key);
    if (!next && e.key === "ArrowUp" && b.handles?.some((h) => h.act === "up" && !h.open)) { this.toggle(b, "up"); return; }
    if (!next && e.key === "ArrowDown" && b.handles?.some((h) => h.act === "down" && !h.open)) { this.toggle(b, "down"); return; }
    if (!next) return;
    n.setAttribute("tabindex", "-1");
    const g = this.els.get(next)!;
    g.setAttribute("tabindex", "0");
    g.focus({ preventScroll: true });
    this.keepVisible(next);
  };

  /* ---------------------------------------------------------------- render */

  private icon(name: string, size = 16) { return this.sdk.icons.render(name, size); }

  private crumbs() {
    const t = this.t, h = this.hist;
    const items = h.length > 5 ? [0, -1, h.length - 3, h.length - 2, h.length - 1] : h.map((_, i) => i);
    return html`<div class="crumbs">
      <button class="ib" aria-label=${t.back} title=${t.back} ?disabled=${h.length < 2} @click=${() => this.back()}>${this.icon("arrow-left")}</button>
      <button class="ib" aria-label=${fill(t.home, { name: h[0]?.name ?? "" })} title=${fill(t.home, { name: h[0]?.name ?? "" })} ?disabled=${h.length < 2} @click=${() => this.back(0)}>${this.icon("house")}</button>
      <ol aria-label=${t.path}>${items.map((i, n) => (i === -1
        ? html`<li aria-hidden="true">…</li>`
        : html`<li>${n ? this.icon("chevron-right", 13) : nothing}<button aria-current=${i === h.length - 1 ? "page" : "false"} @click=${() => this.back(i)}>${h[i].name}</button></li>`))}</ol>
    </div>`;
  }

  private panel() {
    const t = this.t, id = this.sel;
    const b = id ? this.boxOf(id) : undefined;
    if (!id || !b || b.anonymous) return nothing;
    const c = this.card?.slug === b.slug ? this.card : null;
    const list = (label: string, items: Item[] = [], rel: (k: Rel) => string = (k) => t.rel_child[k]) => (items.length
      ? html`<h4>${label}</h4><ul>${items.map((it) => html`<li>${it.slug
        ? html`<button @click=${() => this.pick(it.slug!)}>${it.text || it.note} ${it.label === "half" || it.label === "step" || it.label === "foster" ? html`<small>(${t.sib_rel[it.label]})</small>` : nothing}${it.rel ? html`<small class="rel">(${rel(it.rel)})</small>` : nothing}</button>`
        : html`${it.text}`}</li>`)}</ul>`
      : nothing);
    return html`<aside class="panel" aria-label=${b.name}>
      <button class="ib x" aria-label=${t.close} title=${t.close} @click=${() => this.select(null)}>${this.icon("x")}</button>
      <h3>${b.name}</h3>
      <p class="life">${[b.life, b.born, b.place].filter(Boolean).join(" · ")}</p>
      <div class="acts">
        ${!b.root ? html`<button class="btn" @click=${() => this.go(b.slug!)}>${this.icon("crosshair", 14)} ${t.center}</button>` : nothing}
        <button class="btn" @click=${() => this.sdk.ui.open(`e/${b.slug}`)}>${this.icon("external-link", 14)} ${t.open}</button>
      </div>
      ${c ? html`${list(t.parents, c.parents, (k) => t.rel_parent[k])}${list(t.partners, c.partners)}${list(t.children, c.children)}${list(t.siblings, c.siblings)}` : nothing}
    </aside>`;
  }

  render() {
    const t = this.t;
    if (!this.chart) return html`<div class="pic" .innerHTML=${this.svg}></div>`;
    const full = this.full || document.fullscreenElement === this;
    const hits = this.hits;
    return html`<div class="wrap ${this.full ? "full" : ""}">
      ${this.heading ? html`<div class="title">${this.heading}</div>` : nothing}
      ${this.sideNow() && this.view !== "descendants" && this.view !== "map" ? html`<div class="side">${this.side === "mother" ? t.side_mother : t.side_father}
        <button class="ghost" @click=${() => { this.side = ""; void this.load(this.cur.root); }}>${t.side_both}</button></div>` : nothing}
      <div class="bar">
        ${this.crumbs()}
        <div class="tools">
          <div class="search">
            <span class="si">${this.icon("search", 14)}</span>
            <input type="search" placeholder=${t.find} aria-label=${t.find} autocomplete="off" @input=${this.onFind} @keydown=${this.onFindKey}
              @blur=${() => setTimeout(() => { if (!this.renderRoot.querySelector(".search:focus-within")) this.hits = null; }, 150)}>
            ${hits ? html`<ul class="hits" role="listbox">${hits.length ? hits.map((h, i) => html`<li role="option" aria-selected=${i === this.hitIdx}
                @pointerdown=${(e: Event) => e.preventDefault()} @click=${() => this.pick(h.slug)}>
                <span>${h.name}${h.born ? html` <small>${h.born}</small>` : nothing}</span>
                <small>${this.shown.has(h.slug) ? html`<span class="in">${t.shown}</span> · ` : nothing}${h.life ?? ""}</small></li>`)
              : html`<li aria-disabled="true"><small>${t.nobody}</small></li>`}</ul>` : nothing}
          </div>
          <span class="seg" role="group" aria-label=${t.view}>${(["family", "ancestors", "descendants", "map"] as const).map((v) => html`<button aria-pressed=${this.view === v} @click=${() => this.setView(v)}>${t[v]}</button>`)}</span>
          <span class="gens">${t.generations}
            <button aria-label="−" ?disabled=${this.gens <= 1} @click=${() => this.setView(this.view, this.gens - 1)}>${this.icon("minus", 14)}</button><b>${this.gens}</b>
            <button aria-label="+" ?disabled=${this.gens >= 8} @click=${() => this.setView(this.view, this.gens + 1)}>${this.icon("plus", 14)}</button></span>
          ${this.view === "map" ? nothing : (() => { const all = this.allOpen(); return html`<button class="btn" aria-busy=${this.expanding ? "true" : "false"} ?disabled=${this.expanding} @click=${() => this.expandAll()}>
            ${this.icon(all ? "chevrons-down-up" : "chevrons-up-down", 14)} ${all ? t.collapse_all : t.expand_all}</button>`; })()}
          <button class="ib" aria-label=${t.copy} title=${t.copy} @click=${() => this.copyBlock()}>${this.icon("copy")}</button>
          <button class="ib" aria-label=${t.print} title=${t.print} @click=${() => this.openPrint()}>${this.icon("printer")}</button>
        </div>
      </div>
      ${this.view === "map" ? html`<div class="mapbox"><phx-familymap .sdk=${this.sdk} .root=${this.cur.root} .gens=${this.gens}
          @person=${(e: CustomEvent<string>) => this.go(e.detail)}></phx-familymap></div>` : html`
      <div class="stage" tabindex="-1" @pointerdown=${this.onDown} @pointermove=${this.onMove} @pointerup=${this.onUp} @pointercancel=${this.onUp}
          @dblclick=${this.onDbl} @wheel=${this.onWheel} @keydown=${this.onKey}>
        <svg class="tree" role="tree" aria-label=${this.heading || t.tree}><g class="world"><g class="links"></g><g class="nodes"></g></g></svg>
        <div class="zoom">
          <button class="ib" data-z="in" aria-label=${t.zoom_in} title=${t.zoom_in} @click=${() => this.zoomBy(1.1)}>${this.icon("plus")}</button>
          <span class="pct"></span>
          <button class="ib" data-z="out" aria-label=${t.zoom_out} title=${t.zoom_out} @click=${() => this.zoomBy(1 / 1.1)}>${this.icon("minus")}</button>
          <button class="ib" aria-label=${t.fit} title=${t.fit} @click=${() => this.fit()}>${this.icon("maximize")}</button>
          <button class="ib" aria-label=${t.focus} title=${t.focus} @click=${() => this.centerOn(this.chart?.boxes.find((b) => b.root)?.id ?? "", Math.max(this.cam.k, 0.8))}>${this.icon("crosshair")}</button>
          <button class="ib" aria-label=${full ? t.exit_full : t.full} title=${full ? t.exit_full : t.full} @click=${() => this.toggleFull()}>${this.icon(full ? "minimize-2" : "maximize-2")}</button>
        </div>
        <canvas class="mini" role="img" aria-label=${t.overview} @pointerdown=${this.onMini}></canvas>
        <p class="hint">${full || this.hasAttribute("fill") ? t.hint_full : t.hint}</p>
        ${this.panel()}
      </div>`}
      ${this.printing ? this.printDialog() : nothing}
    </div>`;
  }

  /* ----------------------------------------------------------------- print */

  /** Opens the print dialog with the tree as it is open, with all details. */
  private async openPrint() {
    if (!this.hist.length) return;
    const t = this.t;
    const map = this.view === "map";
    const title = this.heading || fill(map ? t.print_map_default : t.print_default, { name: this.cur.name });
    if (!this.popts || this.popts.map !== map) this.popts = { ...defaultOpts(title), map, ...(map ? { paper: "a3" as Paper } : {}) };
    // The map prints with the background shown on screen, so consent is already given.
    this.pbg = map ? this.$<FamilyMap>("phx-familymap")?.bg ?? "simple" : "simple";
    if (map && this.popts.bg !== "simple") this.popts = { ...this.popts, bg: this.pbg };
    this.pchart = null;
    this.pmap = null;
    this.printing = true;
    const { open, closed } = toggleLists(this.cur.toggles);
    try {
      if (map) {
        const lines = this.$<FamilyMap>("phx-familymap")?.lines ?? 2;
        this.pmap = await this.sdk.tool<MapData>("genealogy.map", { person: this.cur.root, generations: this.gens, lines, lang: this.sdk.ui.locale() });
      } else this.pchart = await this.sdk.tool<Chart>("genealogy.chart", { person: this.cur.root, view: this.view, generations: this.gens, open, closed, side: this.sideNow(), lang: this.sdk.ui.locale(), details: true });
    } catch {
      this.printing = false;
      this.sdk.ui.toast(t.failed, "error");
    }
    await this.updateComplete;
    this.$<HTMLElement>(".pr .dlg button.x")?.focus();
  }

  private closePrint() {
    this.printing = false;
    this.pchart = null;
    this.pmap = null;
    this.$<HTMLElement>(".tools button[aria-label='" + this.t.print + "']")?.focus();
  }

  private setOpt<K extends keyof PrintOpts>(k: K, v: PrintOpts[K]) {
    this.popts = { ...this.popts!, [k]: v };
    this.requestUpdate();
  }

  private printDialog() {
    const t = this.t, o = this.popts!;
    const posters = this.posters();
    const sheets = posters.map((p) => fitSheet(p.w, p.h, o));
    const paperName = (p: Paper) => p.toUpperCase();
    const seg = <V extends string>(k: keyof PrintOpts, vals: [V, string][]) => html`<span class="seg" role="group">${vals.map(([v, label]) =>
      html`<button type="button" aria-pressed=${o[k] === v} @click=${() => this.setOpt(k, v as never)}>${label}</button>`)}</span>`;
    const ck = (k: "places" | "born" | "occupation" | "wedding" | "colors", label: string) =>
      html`<label class="ck"><input type="checkbox" .checked=${o[k]} @change=${(e: Event) => this.setOpt(k, (e.target as HTMLInputElement).checked)}> ${label}</label>`;
    const canSplit = !!this.pchart && !!sideParents(this.pchart);
    let info = html``;
    if (posters.length && this.pmap) {
      const sheet = sheets[0];
      info = html`${fill(t.map_people, { n: this.pmap.people.length, k: this.pmap.places.length })} · ${paperName(o.paper)} ${sheet.landscape ? t.landscape : t.portrait}
        <br>${fill(t.print_map_hint, { paper: paperName(o.paper) })}
        ${o.bg && o.bg !== "simple" ? html`<br>${fill(t.tiles_consent, { host: TILES[o.bg].host })}` : nothing}`;
    } else if (posters.length) {
      const i = sheets.reduce((a, s, j) => (s.namePt < sheets[a].namePt ? j : a), 0);
      const pt = sheets[i].namePt, small = posters[i];
      const better = pt < MIN_PT ? paperFor(small.w, small.h) : null;
      const size = (j: number) => fill(t.print_size, { paper: paperName(o.paper), orient: sheets[j].landscape ? t.landscape : t.portrait, pt: sheets[j].namePt >= 10 ? Math.round(sheets[j].namePt) : sheets[j].namePt.toFixed(1) });
      info = html`${posters.map((p, j) => html`${j ? html`<br>` : nothing}${p.label ? `${p.label}: ` : ""}${fill(t.people, { n: p.people ?? 0 })} · ${size(j)}`)}
        ${pt < MIN_PT ? html`<br><span class="warn">${better ? fill(t.print_small, { paper: paperName(better) }) : o.flow === "down" ? t.print_tiny_turn : t.print_tiny}</span>` : nothing}
        <br>${fill(posters.length > 1 ? t.print_hint_two : t.print_hint, { paper: paperName(o.paper) })}`;
    }
    return html`<div class="pr" @keydown=${(e: KeyboardEvent) => { if (e.key === "Escape") { e.stopPropagation(); this.closePrint(); } }}
        @pointerdown=${(e: Event) => { if (e.target === e.currentTarget) this.closePrint(); }}>
      <div class="dlg" role="dialog" aria-modal="true" aria-label=${o.map ? t.print_map_head : t.print_head}>
        <header><h3>${o.map ? t.print_map_head : t.print_head}</h3><button class="ib x" aria-label=${t.close} title=${t.close} @click=${() => this.closePrint()}>${this.icon("x")}</button></header>
        <div class="body">
          <form @submit=${(e: Event) => e.preventDefault()}>
            <fieldset><legend>${t.paper}</legend>
              <select aria-label=${t.paper} @change=${(e: Event) => this.setOpt("paper", (e.target as HTMLSelectElement).value as Paper)}>
                ${(["a4", "a3", "a2", "a1", "a0"] as Paper[]).map((p) => html`<option value=${p} ?selected=${o.paper === p}>${paperName(p)}</option>`)}
              </select>
            </fieldset>
            <fieldset><legend>${t.orientation}</legend>${seg<Orient>("orient", [["auto", t.auto], ["landscape", t.landscape], ["portrait", t.portrait]])}</fieldset>
            ${o.map ? nothing : html`<fieldset><legend>${t.flow}</legend>${seg<Flow>("flow", [["down", t.flow_down], ["right", t.flow_right]])}</fieldset>
            ${canSplit ? html`<fieldset><legend>${t.split}</legend>${seg<Split>("split", [["one", t.split_one], ["sides", t.split_sides]])}</fieldset>` : nothing}`}
            <fieldset><legend>${t.heading}</legend>
              <input type="text" aria-label=${t.heading} .value=${o.title} @input=${(e: Event) => this.setOpt("title", (e.target as HTMLInputElement).value)}>
            </fieldset>
            ${o.map && this.pbg !== "simple" ? html`<fieldset><legend>${t.map_bg}</legend>${seg("bg", [["simple", t.bg_simple], [this.pbg, this.pbg === "osm" ? "OpenStreetMap" : "OpenTopoMap"]])}</fieldset>` : nothing}
            ${o.map ? nothing : html`<fieldset><legend>${t.dates}</legend>${seg<DateMode>("dates", [["none", t.dates_none], ["years", t.dates_years], ["full", t.dates_full]])}</fieldset>
            <fieldset><legend>${t.content}</legend>
              ${ck("places", t.places)}${ck("born", t.birth_names)}${ck("occupation", t.occupations)}${ck("wedding", t.weddings)}${ck("colors", t.colors)}
            </fieldset>`}
          </form>
          <div class="view ${posters.length > 1 ? "two" : ""}">
            ${posters.length ? posters.map((p, j) => {
              const sheet = sheets[j];
              return html`<div class="page" style="aspect-ratio: ${sheet.wmm} / ${sheet.hmm}; max-width: calc(min(70vh, 640px) * ${sheet.wmm / sheet.hmm} / ${posters.length}); padding: ${(MARGIN / sheet.wmm) * 100}%"
                aria-label=${p.label ?? nothing}><div .innerHTML=${p.svg}></div></div>`;
            }) : html`<p class="loading" role="status">${t.loading}</p>`}
          </div>
        </div>
        <footer>
          <span class="info" aria-live="polite">${info}</span>
          <span class="tools">
            <button class="btn" ?disabled=${!posters.length} @click=${() => this.downloadSvg()}>${this.icon("download", 14)} ${t.download_svg}</button>
            <button class="btn primary" ?disabled=${!posters.length} @click=${() => this.printPoster()}>${this.icon("printer", 14)} ${t.print_go}</button>
          </span>
        </footer>
      </div>
    </div>`;
  }

  /** What goes on the sheets: the tree as one poster or one per parent's side, or the origin map in print colours. */
  private posters(): { svg: string; w: number; h: number; people?: number; label?: string }[] {
    const o = this.popts!, t = this.t, d = this.pmap;
    // The map takes the shape of the sheet (A sizes: √2), the title adds a bit.
    // Tiles at about 120 dpi of the sheet's long side: sharp enough on paper, few requests.
    const [, long] = PAPERS[o.paper];
    if (d) return [mapSvg(d, { paper: true, title: o.title, width: 1400, aspect: o.orient === "portrait" ? 0.66 : 1.5, bg: o.bg ?? "simple", tilePx: Math.round(((long - 2 * MARGIN) / 25.4) * 120), texts: { you: d.name, line: (l) => fill(t.map_line, { name: l }) } })];
    if (!this.pchart) return [];
    const sides = o.split === "sides" ? splitSides(this.pchart) : null, ps = sideParents(this.pchart);
    if (!sides || !ps) return [posterSvg(this.pchart, o)];
    return sides.map((ch, i) => {
      const label = fill(t.side_of, { name: ps[i].name });
      return { ...posterSvg(ch, { ...o, title: o.title ? `${o.title} – ${label}` : label }), label };
    });
  }

  /** A poster's SVG with its size on paper in millimetres. */
  private sizedPoster(p: { svg: string; w: number; h: number }) {
    const sh = fitSheet(p.w, p.h, this.popts!);
    const w = sh.wmm - 2 * MARGIN, h = sh.hmm - 2 * MARGIN;
    return { sheet: sh, svg: p.svg.replace("<svg ", `<svg width="${w}mm" height="${h}mm" preserveAspectRatio="xMidYMid meet" `) };
  }

  /** Prints with the browser's print dialog: only the posters, each on a sheet of the chosen size. */
  private async printPoster() {
    const sized = this.posters().map((p) => this.sizedPoster(p)), id = "phx-familytree-print";
    document.getElementById(id)?.remove();
    document.getElementById(`${id}-style`)?.remove();
    const style = document.createElement("style");
    style.id = `${id}-style`;
    // A named page per poster, so each keeps its own size and orientation.
    style.textContent = `${sized.map((s, i) => `@page phx-poster-${i} { size: ${s.sheet.wmm}mm ${s.sheet.hmm}mm; margin: ${MARGIN}mm; }`).join("\n")}
@page { size: ${sized[0].sheet.wmm}mm ${sized[0].sheet.hmm}mm; margin: ${MARGIN}mm; }
@media screen { #${id} { display: none; } }
@media print {
  html, body { margin: 0 !important; padding: 0 !important; background: #fff !important; }
  body > *:not(#${id}) { display: none !important; }
  #${id} { display: block; print-color-adjust: exact; -webkit-print-color-adjust: exact; }
  #${id} > div { break-after: page; }
  #${id} > div:last-child { break-after: auto; }
  #${id} svg { display: block; }
}`;
    const box = document.createElement("div");
    box.id = id;
    sized.forEach((s, i) => {
      const page = document.createElement("div");
      page.style.setProperty("page", `phx-poster-${i}`);
      page.innerHTML = s.svg;
      box.append(page);
    });
    document.head.append(style);
    document.body.append(box);
    const cleanup = () => { style.remove(); box.remove(); window.removeEventListener("afterprint", cleanup); };
    window.addEventListener("afterprint", cleanup);
    // Map tiles must be loaded before the print dialog takes its picture.
    const imgs = [...box.querySelectorAll("image")];
    if (imgs.length) {
      this.sdk.ui.toast(fill(this.t.print_tiles, { n: imgs.length }));
      await Promise.race([Promise.all([...new Set(imgs.map((i) => i.getAttribute("href") ?? ""))].map(loadImage)), sleep(15000)]);
    }
    window.print();
  }

  private async downloadSvg() {
    const fileName = (s: string) => s.replace(/[^\p{L}\p{N}]+/gu, "-").replace(/^-|-$/g, "");
    const name = fileName(this.popts!.title || this.t.tree) || "family-tree";
    const posters = this.posters();
    for (const [i, p] of posters.entries()) {
      let { svg } = this.sizedPoster(p);
      // Tiles go into the file, so it opens without the network (falls back to the links).
      const hrefs = [...new Set([...svg.matchAll(/href="(https:\/\/[^"]+)"/g)].map((m) => m[1]))];
      if (hrefs.length) {
        this.sdk.ui.toast(fill(this.t.print_tiles, { n: hrefs.length }));
        const data = await Promise.all(hrefs.map((h) => dataUrl(h).catch(() => h)));
        hrefs.forEach((h, j) => { svg = svg.split(`href="${h}"`).join(`href="${data[j]}"`); });
      }
      const url = URL.createObjectURL(new Blob([`<?xml version="1.0" encoding="UTF-8"?>\n${svg}`], { type: "image/svg+xml" }));
      const a = document.createElement("a");
      a.href = url;
      a.download = `${name}${p.label ? `-${fileName(p.label) || i + 1}` : ""}.svg`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      // Browsers take one download at a time from a click.
      if (i < posters.length - 1) await sleep(400);
    }
  }
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
const loadImage = (src: string) => new Promise<void>((r) => { const i = new Image(); i.onload = i.onerror = () => r(); i.src = src; });
async function dataUrl(src: string): Promise<string> {
  const res = await fetch(src);
  if (!res.ok) throw new Error(String(res.status));
  const blob = await res.blob();
  return new Promise((r, j) => { const f = new FileReader(); f.onload = () => r(String(f.result)); f.onerror = j; f.readAsDataURL(blob); });
}

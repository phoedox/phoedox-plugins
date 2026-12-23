// Floor plan document (ADR-0034, a plugin document type since ADR-0087):
// rooms as polygons, walls with doors and windows, devices and photos as
// points, all in millimetres. Viewing links to the entries; editing happens
// in the shared draft that Phoedox runs around this element (DocTypeElement
// with drafts): Phoedox sets content, editable, editing and peers, keeps the
// draft in step with everyone editing it and publishes it; this element only
// draws and sends every change with emitDocChange.

import { css, emitDocChange, emitDocCursor, html, nothing, PhxElement, svg, type DocPeer, type Edge, type Entity, type FileInfo, type Model } from "@phoedox/sdk";
import {
  CABLE_KINDS, DOOR_WIDTH, ROOM_COLORS, WALL_THICKNESS, WINDOW_WIDTH, areaM2, bounds, calibrate, clampOpening, distance, labelPoint, metres, nearestWall, newId,
  normalizePlan, onWall, openingSpan, orthogonal, planForSave, roomAt, roomsLargestFirst, snap, snapToEnds, wallLength, wallOutline,
  type FloorCable, type FloorDevice, type FloorMeasurement, type FloorOpening, type FloorRoom, type FloorWall, type Floorplan, type Pt, type Pt3,
} from "./floorplan";
import { ImportError, addImport, parseImport, type ImportResult } from "./floorplan-import";
import { numberLocale, translator, type Key, type Translate } from "./i18n";
import type { PhxPlan3D, PlanInput, RichEdge } from "./plan3d";
import { richEdges } from "./plan3d-model";
import { speedTest } from "./speedtest";
import { base, follow, kebab } from "./styles";
import { heatColor, heatGrid, quality, roomStats, type Metric } from "./wifi-heat";

type Tool = "select" | "room" | "wall" | "opening" | "device" | "photo" | "cable" | "measure" | "calibrate";
type Box = { x: number; y: number; w: number; h: number };
/** What the side panel asks for before something is added. */
type Pending =
  | { kind: "room"; points: Pt[] } | { kind: "device"; at: Pt } | { kind: "calibrate"; a: Pt; b: Pt }
  | { kind: "opening"; wall: string; offset: number } | { kind: "import"; result: ImportResult; name: string }
  | { kind: "cable"; points: Pt3[] } | { kind: "measure"; at: Pt };
type Drag =
  | { kind: "pan"; from: Pt; box: Box } | { kind: "device" | "photo"; id: string } | { kind: "vertex"; room: string; index: number }
  | { kind: "wallEnd"; wall: string; end: "a" | "b" } | { kind: "opening"; id: string } | { kind: "cvertex"; cable: string; index: number };
type DocInfo = { id: string; slug: string; type: string; title: string; version: number };

const GRID = 100; // snap: 10 cm
const NEW = "__new__";
const SNAP_PX = 12;
/** Arrays of the plan that Phoedox shares item by item in the live draft. */
export const LIVE_COLLECTIONS = ["rooms", "devices", "walls", "openings", "photos", "cables", "measurements"];

const isImage = (mime: string) => /^image\/(png|jpeg|gif|webp|avif|svg\+xml)/.test(mime);
/** A pointer another person shares ([x, y] in mm), if it is one. */
const peerCursor = (c: unknown): Pt | undefined =>
  Array.isArray(c) && c.length >= 2 && Number.isFinite(c[0]) && Number.isFinite(c[1]) ? [Number(c[0]), Number(c[1])] : undefined;
/** The message of a failed SDK call (the app's translated text), else a general one. */
const failure = (err: unknown, t: Translate) => {
  const text = (err as { text?: unknown } | null)?.text;
  return typeof text === "string" && text ? text : t("common.error");
};

export class PhxFloorplan extends PhxElement {
  static properties = {
    project: {}, doc: { attribute: false }, content: { attribute: false }, editable: { type: Boolean }, editing: { type: Boolean },
    peers: { attribute: false }, locale: {},
    plan: { state: true }, tool: { state: true }, selected: { state: true }, chain: { state: true },
    cursor: { state: true }, pending: { state: true }, entities: { state: true }, model: { state: true }, kindNames: { state: true }, box: { state: true },
    busy: { state: true }, photo: { state: true }, heat: { state: true }, speed: { state: true }, wallThickness: { state: true }, cableHeight: { state: true },
    view3d: { state: true }, cut: { state: true }, others: { state: true }, edges: { state: true }, dropping: { state: true },
  };
  static styles = [base, css`
    :host { display: block; }
    .wrap { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; }
    .heat rect { opacity: .32; pointer-events: none; }
    .meas circle { fill: var(--fg); stroke: var(--surface); stroke-width: 2px; vector-effect: non-scaling-stroke; }
    .meas.sel circle { fill: var(--accent); }
    .meas text { fill: var(--fg); stroke: var(--surface); paint-order: stroke; }
    .speeds { margin-top: 14px; font-size: 14px; }
    .speeds table { border-collapse: collapse; } .speeds th, .speeds td { border-bottom: 1px solid var(--line); padding: 4px 10px; text-align: left; }
    .wrap.edit { grid-template-columns: minmax(0, 1fr) 280px; }
    .stage { position: relative; border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.5); background: var(--surface); overflow: hidden; }
    .stage.drop { outline: 2px dashed var(--accent); outline-offset: -4px; }
    svg.plan { display: block; width: 100%; height: min(70vh, 640px); touch-action: none; user-select: none; }
    .edit svg.plan { cursor: crosshair; } .edit.t-select svg.plan { cursor: default; }
    .grid { stroke: var(--line); }
    .room { stroke: var(--fg); stroke-linejoin: round; vector-effect: non-scaling-stroke; stroke-width: 1.5; }
    .room.c-gray { fill: var(--tb-gray); } .room.c-red { fill: var(--tb-red); } .room.c-orange { fill: var(--tb-orange); } .room.c-yellow { fill: var(--tb-yellow); }
    .room.c-green { fill: var(--tb-green); } .room.c-blue { fill: var(--tb-blue); } .room.c-purple { fill: var(--tb-purple); } .room.c-pink { fill: var(--tb-pink); }
    .walls .room { stroke-width: 0.75; stroke: var(--muted); }
    .room.link { cursor: pointer; }
    .room.sel { stroke: var(--accent); stroke-width: 3; }
    .wall { fill: var(--fg); stroke: var(--fg); stroke-width: 0.5; vector-effect: non-scaling-stroke; }
    .wall.sel { fill: var(--accent); stroke: var(--accent); }
    .gap { fill: var(--surface); stroke: none; }
    .leaf { fill: none; stroke: var(--fg); stroke-width: 1; vector-effect: non-scaling-stroke; }
    .win { stroke: var(--wire); stroke-width: 1.5; vector-effect: non-scaling-stroke; }
    .opening.sel .leaf, .opening.sel .win { stroke: var(--accent); stroke-width: 2.5; }
    .opening { cursor: pointer; }
    @media (hover: hover) and (pointer: fine) { .room.link:hover { stroke: var(--accent); } .dev:hover circle, .photo:hover circle { stroke: var(--fg); } }
    text { fill: var(--fg); font-family: var(--font-body); paint-order: stroke; stroke: var(--surface); stroke-linejoin: round; pointer-events: none; }
    text.area { fill: var(--muted); }
    .dev, .photo { cursor: pointer; color: var(--surface); }
    .dev circle { fill: var(--accent); stroke: var(--surface); vector-effect: non-scaling-stroke; stroke-width: 2; }
    .photo circle { fill: var(--wire); stroke: var(--surface); vector-effect: non-scaling-stroke; stroke-width: 2; }
    .dev.sel circle, .photo.sel circle { stroke: var(--fg); stroke-width: 3; }
    .dev svg, .photo svg { pointer-events: none; }
    .draft { fill: color-mix(in srgb, var(--accent) 12%, transparent); stroke: var(--accent); stroke-dasharray: 6 4; vector-effect: non-scaling-stroke; stroke-width: 2; }
    .vertex { fill: var(--surface); stroke: var(--accent); vector-effect: non-scaling-stroke; stroke-width: 2; cursor: move; }
    .measure { stroke: var(--wire); stroke-width: 2; vector-effect: non-scaling-stroke; }
    .cable { fill: none; stroke-width: 3; vector-effect: non-scaling-stroke; stroke-linecap: round; stroke-linejoin: round; pointer-events: none; }
    .cable.network { stroke: var(--wire); } .cable.power { stroke: var(--bad); } .cable.coax { stroke: var(--signal); } .cable.other { stroke: var(--muted); }
    .cable.sel { stroke-width: 5; }
    .cable-hit { fill: none; stroke: transparent; stroke-width: 14; vector-effect: non-scaling-stroke; cursor: pointer; }
    .peer { pointer-events: none; }
    .peer text { stroke-width: 0; paint-order: normal; fill: var(--surface); font-weight: 600; }
    .zoom { position: absolute; right: 8px; bottom: 8px; display: flex; gap: 4px; }
    .zoom button { padding: 4px 7px; }
    .bar { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; margin-bottom: 8px; }
    .bar .tools { display: inline-flex; flex-wrap: wrap; border: 1px solid var(--line); border-radius: var(--radius, 8px); overflow: hidden; }
    .bar .tools button { border: 0; border-radius: 0; padding: 6px 10px; background: var(--surface); color: var(--fg); }
    .bar .tools button[aria-pressed="true"] { background: var(--accent-soft); color: var(--accent); }
    .bar .spacer { flex: 1; }
    .bar label.check { display: inline-flex; gap: 6px; align-items: center; font-size: 14px; }
    .bar label.check select { width: auto; }
    .bar button.icon { padding: 6px 8px; }
    aside { display: grid; gap: 12px; align-content: start; font-size: 14px; }
    aside section { border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.25); padding: 10px 12px; display: grid; gap: 8px; background: var(--surface); }
    aside h3 { margin: 0; font-size: 14px; }
    aside img { width: 100%; border-radius: var(--radius, 8px); max-height: 180px; object-fit: cover; }
    aside textarea { font: inherit; font-size: 14px; color: var(--fg); background: var(--input-bg, var(--surface)); border: 1px solid var(--input-border, var(--line));
      border-radius: var(--radius, 8px); padding: 8px 10px; width: 100%; min-height: 72px; resize: vertical; }
    .hint { font-size: 13px; color: var(--muted); margin: 0; }
    .swatches { display: flex; gap: 4px; flex-wrap: wrap; }
    .swatches button { width: 24px; height: 24px; padding: 0; border-radius: calc(var(--radius, 8px) * 0.75); border: 1px solid var(--line); }
    .swatches button[aria-pressed="true"] { outline: 2px solid var(--accent); outline-offset: 1px; }
    .swatches .s-gray { background: var(--tb-gray); } .swatches .s-red { background: var(--tb-red); } .swatches .s-orange { background: var(--tb-orange); } .swatches .s-yellow { background: var(--tb-yellow); }
    .swatches .s-green { background: var(--tb-green); } .swatches .s-blue { background: var(--tb-blue); } .swatches .s-purple { background: var(--tb-purple); } .swatches .s-pink { background: var(--tb-pink); }
    table { width: 100%; border-collapse: collapse; font-size: 14px; margin-top: 12px; }
    td, th { text-align: left; padding: 5px 8px 5px 0; border-bottom: 1px solid var(--line); vertical-align: top; }
    th { font-weight: 600; color: var(--muted); font-size: 12px; }
    td.num { white-space: nowrap; font-variant-numeric: tabular-nums; }
    .row { gap: 6px; }
    dialog { border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.5); padding: 12px; max-width: min(92vw, 1100px); background: var(--surface); color: var(--fg); }
    dialog::backdrop { background: color-mix(in srgb, var(--fg) 45%, transparent); }
    dialog img { display: block; max-width: 100%; max-height: 78vh; border-radius: var(--radius, 8px); }
    dialog .row { justify-content: space-between; align-items: center; margin-top: 8px; }
    @media (max-width: 860px) { .wrap.edit { grid-template-columns: minmax(0, 1fr); } }
  `];

  // ---- set by Phoedox (DocTypeElement) ------------------------------------
  declare project: string;
  declare doc: DocInfo | undefined;
  /** The plan JSON: the published document, or the live draft while editing. */
  declare content: Record<string, unknown> | undefined;
  /** True only while this person edits the shared draft. */
  declare editable: boolean;
  declare editing: boolean;
  /** The others in the live draft; cursor is the [x, y] they share. */
  declare peers: DocPeer[];
  declare locale: string;
  /** Read by Phoedox: these arrays are shared item by item in the live draft. */
  liveCollections: string[];

  // ---- own state -------------------------------------------------------------
  declare plan: Floorplan;
  declare tool: Tool;
  declare selected: string;
  /** Points of the room or wall being drawn. */
  declare chain: Pt[];
  declare cursor: Pt | undefined;
  declare pending: Pending | undefined;
  /** Heat map layer: off, signal strength or download speed. */
  declare heat: "" | Metric;
  /** Speed test running at the pending measurement ("" when idle). */
  declare speed: "" | "ping" | "down" | "up";
  declare entities: Entity[];
  declare model: Model | undefined;
  /** kind id → name in the reader's language. */
  declare kindNames: Map<string, string>;
  declare box: Box;
  declare busy: boolean;
  /** The photo shown large (view mode). */
  declare photo: string;
  declare wallThickness: number;
  /** Height above the floor (mm) for new cable points. */
  declare cableHeight: number;
  /** 3D view (three.js, loaded on demand). */
  declare view3d: boolean;
  declare cut: boolean;
  /** The project's other floor plans, for the building view. */
  declare others: PlanInput[] | undefined;
  declare edges: RichEdge[];
  declare dropping: boolean;

  private plans3dCache?: [Floorplan, PlanInput[] | undefined, PlanInput[]];
  private drag?: Drag;
  private loadedFor = "";
  private photoAt?: Pt;
  /** The content this element sent last (Phoedox hands it back as content). */
  private emitted?: Record<string, unknown>;
  private lastCursor = "";
  private cableChain: Pt3[] = [];
  private pendingColor = "gray";
  private newDevice = false;
  private tCache?: [string, Translate];
  /** Icon elements per marker, kept between renders (the SDK returns a new element each call). */
  private icons = new Map<string, unknown>();

  constructor() {
    super();
    this.project = "";
    this.doc = undefined;
    this.content = undefined;
    this.editable = false;
    this.editing = false;
    this.peers = [];
    this.locale = "";
    this.liveCollections = LIVE_COLLECTIONS;
    this.plan = normalizePlan(undefined);
    this.tool = "select";
    this.selected = "";
    this.chain = [];
    this.cursor = undefined;
    this.pending = undefined;
    this.heat = "";
    this.speed = "";
    this.entities = [];
    this.model = undefined;
    this.kindNames = new Map();
    this.box = { x: 0, y: 0, w: 20000, h: 15000 };
    this.busy = false;
    this.photo = "";
    this.wallThickness = WALL_THICKNESS;
    this.cableHeight = 300;
    this.view3d = false;
    this.cut = false;
    this.others = undefined;
    this.edges = [];
    this.dropping = false;
  }

  /** The reader's language: what Phoedox set, else the SDK's. */
  private get loc() {
    return this.locale || this.sdk?.ui.locale() || "en";
  }

  private get t(): Translate {
    const loc = this.loc;
    if (this.tCache?.[0] !== loc) this.tCache = [loc, translator(loc)];
    return this.tCache[1];
  }

  private icon(name: string, size = 16) {
    return this.sdk.icons.render(name, size);
  }

  /** A marker's icon (24 units, scaled by the caller), the same element as long as the icon stays. */
  private markerIcon(id: string, name: string) {
    const key = `${id}|${name}`;
    let el = this.icons.get(key);
    if (!el) this.icons.set(key, (el = this.sdk.icons.render(name, 24)));
    return el;
  }

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has("content") && this.content !== this.emitted) {
      // Initially, after publishing, or because someone else changed the shared draft.
      this.plan = normalizePlan(this.content as Partial<Floorplan> | undefined);
    }
    if (changed.has("editable")) {
      if (this.editable) this.view3d = false;
      // Leaving or entering the draft starts without half-drawn things.
      this.tool = "select";
      this.chain = [];
      this.cableChain = [];
      this.pending = undefined;
      this.cursor = undefined;
      this.selected = "";
      this.drag = undefined;
    }
    const key = `${this.doc?.id}@${this.doc?.version}`;
    if (this.doc && key !== this.loadedFor && !this.editable) {
      this.loadedFor = key;
      this.fit();
      void this.loadEntities();
    }
  }

  private async loadEntities() {
    if (!this.sdk) return;
    const [graph, model] = await Promise.all([
      this.sdk.graph.all().catch(() => ({ entities: [] as Entity[], edges: [] as Edge[] })),
      this.sdk.model.get().catch(() => undefined),
    ]);
    this.entities = graph?.entities ?? [];
    this.edges = richEdges(this.entities, graph?.edges ?? []);
    this.model = model;
    const names = await Promise.all((model?.kinds ?? []).map(async (k) => [k.id, await this.sdk.model.kindName(k.id).catch(() => k.name ?? k.id)] as const));
    this.kindNames = new Map(names);
  }

  private entity(slug?: string) {
    return slug ? this.entities.find((e) => e.slug === slug) : undefined;
  }

  private kind(id: string) {
    return this.model?.kinds.find((k) => k.id === id);
  }

  private kindName(id: string) {
    return this.kindNames.get(id) ?? this.kind(id)?.name ?? id;
  }

  private open(path: string) {
    this.sdk.ui.open(path);
  }

  /** A link to an entry that opens it in the app. */
  private entryLink(slug: string | undefined, text: string) {
    if (!slug) return text;
    return html`<a href=${this.project ? `/p/${this.project}/e/${slug}` : "#"} @click=${(e: MouseEvent) => follow(e, () => this.open(`e/${slug}`))}>${text}</a>`;
  }

  // ---- sending changes -------------------------------------------------------

  /** Changes the plan locally and sends it to Phoedox (saved, or shared in the live draft). */
  private change(fn: (p: Floorplan) => void) {
    const next = structuredClone(this.plan);
    fn(next);
    this.commit(next);
  }

  private commit(next: Floorplan) {
    this.plan = next;
    this.emitted = planForSave(next) as Record<string, unknown>;
    emitDocChange(this, this.emitted);
  }

  /** Shares the pointer (plan millimetres) with the others in the draft. */
  private shareCursor(at?: Pt) {
    const key = at ? `${Math.round(at[0])},${Math.round(at[1])}` : "";
    if (key === this.lastCursor) return;
    this.lastCursor = key;
    if (at) emitDocCursor(this, [Math.round(at[0]), Math.round(at[1])]);
    else emitDocCursor(this);
  }

  // ---- coordinates -------------------------------------------------------

  private get svgEl() {
    return this.renderRoot.querySelector<SVGSVGElement>("svg.plan");
  }

  /** Pointer position in plan millimetres. */
  private toPlan(e: { clientX: number; clientY: number }): Pt {
    const m = this.svgEl!.getScreenCTM()!.inverse();
    const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(m);
    return [p.x, p.y];
  }

  /** Millimetres per screen pixel at the current zoom. */
  private get mmPerPx() {
    const el = this.svgEl;
    if (!el) return this.box.w / 800;
    const r = el.getBoundingClientRect();
    return Math.max(this.box.w / r.width, this.box.h / r.height);
  }

  private fit() {
    const pad = Math.max(this.plan.width, this.plan.height) * 0.04;
    this.box = { x: -pad, y: -pad, w: this.plan.width + 2 * pad, h: this.plan.height + 2 * pad };
  }

  private zoom(factor: number, at?: Pt) {
    const [cx, cy] = at ?? [this.box.x + this.box.w / 2, this.box.y + this.box.h / 2];
    const w = Math.min(Math.max(this.box.w * factor, 500), Math.max(this.plan.width, this.plan.height) * 6);
    const f = w / this.box.w;
    this.box = { x: cx - (cx - this.box.x) * f, y: cy - (cy - this.box.y) * f, w, h: this.box.h * f };
  }

  private onWheel = (e: WheelEvent) => {
    // In view mode the page scrolls; zoom needs Ctrl/⌘ (or a pinch, which sends ctrlKey).
    if (!this.editable && !e.ctrlKey && !e.metaKey) return;
    e.preventDefault();
    this.zoom(Math.exp(e.deltaY * 0.0015), this.toPlan(e));
  };

  // ---- 3D --------------------------------------------------------------

  private async show3d(on: boolean) {
    if (!on) {
      this.view3d = false;
      return;
    }
    this.busy = true;
    try {
      await import("./plan3d");
      this.view3d = true;
      if (!this.others) void this.loadOthers();
    } catch {
      this.sdk.ui.toast(this.t("plan3d.no_webgl"), "error");
    } finally {
      this.busy = false;
    }
  }

  private async loadOthers() {
    const list = (await this.sdk.docs.list("floorplan").catch(() => [])) ?? [];
    const docs = await Promise.all(list.filter((d) => d.id !== this.doc?.id).map((d) => this.sdk.docs.get(d.id).catch(() => undefined)));
    this.others = docs.filter((d): d is NonNullable<typeof d> => !!d).map((d) => {
      const plan = normalizePlan(d.content as Partial<Floorplan>);
      return { plan, floor: plan.floor, title: d.title };
    });
  }

  private plans3d(): PlanInput[] {
    // All storeys of the project; the 3D view shows this page's one first.
    const own = { plan: this.plan, floor: this.plan.floor, title: this.doc?.title, own: true };
    if (this.plans3dCache?.[0] === own.plan && this.plans3dCache[1] === this.others) return this.plans3dCache[2];
    const list = [own, ...(this.others ?? [])];
    this.plans3dCache = [own.plan, this.others, list];
    return list;
  }

  // ---- editing -----------------------------------------------------------

  private gridded(e: PointerEvent, from?: Pt): Pt {
    const [x, y] = this.toPlan(e);
    let p: Pt = e.altKey ? [Math.round(x), Math.round(y)] : [snap(x, GRID), snap(y, GRID)];
    if (e.shiftKey && from) p = orthogonal(from, p);
    return p;
  }

  /** For walls: the end of another wall nearby, else the grid. */
  private wallPoint(e: PointerEvent, from?: Pt, skip?: string): Pt {
    const end = e.altKey ? undefined : snapToEnds(this.plan, this.toPlan(e), SNAP_PX * this.mmPerPx, skip);
    return end ? [end[0], end[1]] : this.gridded(e, from);
  }

  /** A device near a point (for cable ends). */
  private deviceNear(p: Pt): FloorDevice | undefined {
    let best: FloorDevice | undefined;
    let bestD = SNAP_PX * this.mmPerPx;
    for (const d of this.plan.devices) {
      const dist = distance([d.x, d.y], p);
      if (dist < bestD) [best, bestD] = [d, dist];
    }
    return best;
  }

  private cablePoint(e: PointerEvent): Pt3 {
    const raw = this.toPlan(e);
    const dev = e.altKey ? undefined : this.deviceNear(raw);
    const p = dev ? ([dev.x, dev.y] as Pt) : this.gridded(e, this.chain[this.chain.length - 1]);
    return [p[0], p[1], this.cableHeight];
  }

  private finishCable() {
    if (this.cableChain.length >= 2) this.pending = { kind: "cable", points: this.cableChain };
    this.cableChain = [];
    this.chain = [];
  }

  private openPhoto(id: string) {
    this.photo = id;
    void this.updateComplete.then(() => this.renderRoot.querySelector<HTMLDialogElement>("dialog.photo")?.showModal());
  }

  private onDown(e: PointerEvent) {
    if (e.button !== 0) return;
    const target = e.target as Element;
    const ds = (sel: string, key: string) => (target.closest(`[data-${sel}]`) as HTMLElement | SVGElement | null)?.dataset[key];
    const devId = ds("dev", "dev");
    const photoId = ds("photo", "photo");
    const roomId = ds("room", "room");
    const wallId = ds("wall", "wall");
    const openingId = ds("opening", "opening");
    const measureId = ds("measure", "measure");
    if (!this.editable) {
      if (photoId) return this.openPhoto(photoId);
      const slug = devId ? this.plan.devices.find((d) => d.id === devId)?.entity
        : roomId ? this.plan.rooms.find((r) => r.id === roomId)?.entity : undefined;
      if (slug) this.open(`e/${slug}`);
      else this.startPan(e);
      return;
    }
    if (this.pending) return;
    switch (this.tool) {
      case "room": {
        const p = this.gridded(e, this.chain[this.chain.length - 1]);
        const first = this.chain[0];
        if (first && this.chain.length >= 3 && distance(first, p) < 10 * this.mmPerPx) this.closeRoom();
        else this.chain = [...this.chain, p];
        return;
      }
      case "wall": {
        const last = this.chain[this.chain.length - 1];
        const p = this.wallPoint(e, last);
        if (last && distance(last, p) > 0) {
          const w: FloorWall = { id: newId("w"), a: last, b: p, thickness: this.wallThickness };
          this.change((q) => q.walls.push(w));
        }
        this.chain = [p];
        return;
      }
      case "opening": {
        const hit = nearestWall(this.plan, this.toPlan(e), SNAP_PX * this.mmPerPx);
        if (hit) this.pending = { kind: "opening", wall: hit.wall.id, offset: hit.offset };
        else this.sdk.ui.toast(this.t("plan.hint_opening"));
        return;
      }
      case "device":
        this.pending = { kind: "device", at: this.gridded(e) };
        return;
      case "cable": {
        this.cableChain = [...this.cableChain, this.cablePoint(e)];
        this.chain = this.cableChain.map((q) => [q[0], q[1]] as Pt);
        return;
      }
      case "measure":
        this.pending = { kind: "measure", at: this.toPlan(e) };
        return;
      case "photo":
        this.photoAt = this.toPlan(e);
        this.renderRoot.querySelector<HTMLInputElement>("input.photo-file")?.click();
        return;
      case "calibrate": {
        const p = this.toPlan(e);
        if (this.chain.length === 0) this.chain = [p];
        else {
          this.pending = { kind: "calibrate", a: this.chain[0], b: p };
          this.chain = [];
        }
        return;
      }
    }
    // select
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
    const cvertex = target.closest<SVGElement>("[data-cvertex]");
    const cableId = ds("cable", "cable");
    if (cvertex) {
      this.drag = { kind: "cvertex", cable: cvertex.dataset.cvertex!, index: Number(cvertex.dataset.index) };
      return;
    }
    if (cableId && !openingId && !devId && !photoId) {
      this.selected = cableId;
      return;
    }
    const vertex = target.closest<SVGElement>("[data-vertex]");
    const end = target.closest<SVGElement>("[data-end]");
    if (vertex) {
      this.drag = { kind: "vertex", room: vertex.dataset.vertex!, index: Number(vertex.dataset.index) };
    } else if (end) {
      this.drag = { kind: "wallEnd", wall: end.dataset.end!, end: end.dataset.which as "a" | "b" };
    } else if (openingId) {
      this.selected = openingId;
      this.drag = { kind: "opening", id: openingId };
    } else if (devId) {
      this.selected = devId;
      this.drag = { kind: "device", id: devId };
    } else if (photoId) {
      this.selected = photoId;
      this.drag = { kind: "photo", id: photoId };
    } else if (measureId) {
      this.selected = measureId;
    } else if (wallId) {
      this.selected = wallId;
    } else if (roomId) {
      this.selected = roomId;
    } else {
      this.selected = "";
      this.startPan(e);
    }
  }

  private startPan(e: PointerEvent) {
    (e.currentTarget as Element)?.setPointerCapture?.(e.pointerId);
    this.drag = { kind: "pan", from: [e.clientX, e.clientY], box: { ...this.box } };
  }

  private onMove(e: PointerEvent) {
    if (this.editable) {
      const at = this.toPlan(e);
      this.shareCursor(at);
      if (this.tool === "room") this.cursor = this.gridded(e, this.chain[this.chain.length - 1]);
      else if (this.tool === "wall") this.cursor = this.wallPoint(e, this.chain[this.chain.length - 1]);
      else if (this.tool === "cable") this.cursor = this.cablePoint(e).slice(0, 2) as Pt;
      else if (this.tool === "calibrate") this.cursor = at;
    }
    const d = this.drag;
    if (!d) return;
    if (d.kind === "pan") {
      const k = this.mmPerPx;
      this.box = { ...d.box, x: d.box.x - (e.clientX - d.from[0]) * k, y: d.box.y - (e.clientY - d.from[1]) * k };
      return;
    }
    if (!this.editable) return;
    if (d.kind === "device") {
      const [x, y] = this.gridded(e);
      const dev = this.plan.devices.find((v) => v.id === d.id);
      if (!dev || (dev.x === x && dev.y === y)) return;
      this.change((p) => Object.assign(p.devices.find((v) => v.id === d.id)!, { x, y }));
    } else if (d.kind === "photo") {
      const [x, y] = this.toPlan(e).map(Math.round);
      if (!this.plan.photos.some((v) => v.id === d.id)) return;
      this.change((p) => Object.assign(p.photos.find((v) => v.id === d.id)!, { x, y }));
    } else if (d.kind === "vertex") {
      const pt = this.gridded(e);
      const room = this.plan.rooms.find((r) => r.id === d.room);
      if (!room?.points[d.index] || (room.points[d.index][0] === pt[0] && room.points[d.index][1] === pt[1])) return;
      this.change((p) => { p.rooms.find((r) => r.id === d.room)!.points[d.index] = pt; });
    } else if (d.kind === "wallEnd") {
      const w = this.plan.walls.find((x) => x.id === d.wall);
      if (!w) return;
      const pt = this.wallPoint(e, d.end === "a" ? w.b : w.a, w.id);
      if (distance(pt, d.end === "a" ? w.b : w.a) < 100) return;
      if (w[d.end][0] === pt[0] && w[d.end][1] === pt[1]) return;
      this.change((p) => {
        const ww = p.walls.find((x) => x.id === d.wall)!;
        ww[d.end] = pt;
        // Openings stay inside the shorter or longer wall.
        const len = wallLength(ww);
        for (const o of p.openings) if (o.wall === ww.id) { o.width = Math.min(o.width, len); o.offset = clampOpening(len, o.offset, o.width); }
      });
    } else if (d.kind === "cvertex") {
      const p = this.cablePoint(e);
      const cable = this.plan.cables.find((x) => x.id === d.cable);
      if (!cable?.points[d.index]) return;
      this.change((q) => {
        const pts = q.cables.find((x) => x.id === d.cable)!.points;
        pts[d.index] = [p[0], p[1], pts[d.index][2]];
      });
    } else if (d.kind === "opening") {
      const o = this.plan.openings.find((x) => x.id === d.id);
      const w = o && this.plan.walls.find((x) => x.id === o.wall);
      if (!o || !w) return;
      const offset = clampOpening(wallLength(w), Math.round(onWall(w, this.toPlan(e)).offset / 10) * 10, o.width);
      if (offset === o.offset) return;
      this.change((p) => { p.openings.find((x) => x.id === d.id)!.offset = offset; });
    }
  }

  private onUp() {
    this.drag = undefined;
  }

  private onLeave() {
    this.cursor = undefined;
    if (this.editable) this.shareCursor();
  }

  private onDblClick() {
    if (!this.editable) return;
    if (this.tool === "room" && this.chain.length >= 3) this.closeRoom();
    else if (this.tool === "wall") this.chain = [];
    else if (this.tool === "cable") this.finishCable();
  }

  // Undo and redo belong to Phoedox's bar around the element (live draft).
  private onKey = (e: KeyboardEvent) => {
    if (!this.editable || (e.composedPath()[0] as HTMLElement).closest?.("input, select, textarea")) return;
    if (e.key === "Escape") {
      if (this.chain.length) {
        this.chain = [];
        this.cableChain = [];
      } else if (this.pending) this.pending = undefined;
      else this.selected = "";
    } else if (e.key === "Enter" && this.tool === "room" && this.chain.length >= 3) {
      this.closeRoom();
    } else if (e.key === "Enter" && this.tool === "wall") {
      this.chain = [];
    } else if (e.key === "Enter" && this.tool === "cable") {
      this.finishCable();
    } else if (e.key === "Backspace" && this.chain.length && this.tool === "room") {
      this.chain = this.chain.slice(0, -1);
    } else if ((e.key === "Delete" || e.key === "Backspace") && this.selected) {
      this.removeSelected();
    } else return;
    e.preventDefault();
  };

  private closeRoom() {
    this.pending = { kind: "room", points: this.chain };
    this.chain = [];
    this.cursor = undefined;
  }

  private setTool(tool: Tool) {
    this.tool = tool;
    this.chain = [];
    this.cableChain = [];
    this.pending = undefined;
    this.cursor = undefined;
  }

  private removeSelected = () => {
    const id = this.selected;
    this.change((p) => {
      p.rooms = p.rooms.filter((r) => r.id !== id);
      p.devices = p.devices.filter((d) => d.id !== id);
      p.walls = p.walls.filter((w) => w.id !== id);
      p.openings = p.openings.filter((o) => o.id !== id && o.wall !== id);
      p.photos = p.photos.filter((f) => f.id !== id);
      p.cables = p.cables.filter((c) => c.id !== id);
      p.measurements = p.measurements.filter((m) => m.id !== id);
    });
    this.selected = "";
  };

  /** Resolves the entry choice of a form: an existing slug or a new entry. */
  private async entryFor(choice: string, kind: string, name: string): Promise<string | undefined> {
    if (choice !== NEW) return choice || undefined;
    if (!name) return undefined;
    // null: the new entry became a suggestion for review.
    const created = await this.sdk.graph.create(kind, name);
    if (!created) return undefined;
    this.entities = [...this.entities, created];
    return created.slug;
  }

  private submitPending = async (e: SubmitEvent) => {
    e.preventDefault();
    const f = new FormData(e.target as HTMLFormElement);
    const s = (k: string) => String(f.get(k) ?? "").trim();
    const num = (k: string) => Number(s(k).replace(",", "."));
    const pend = this.pending!;
    this.busy = true;
    try {
      if (pend.kind === "room") {
        const entity = await this.entryFor(s("entity"), "room", s("name"));
        const room: FloorRoom = { id: newId("r"), name: s("name"), entity, color: s("color") || undefined, points: pend.points };
        this.change((p) => p.rooms.push(room));
        this.selected = room.id;
      } else if (pend.kind === "device") {
        const entity = await this.entryFor(s("entity"), s("kind") || "device", s("name"));
        if (!entity) return;
        const dev: FloorDevice = { id: newId("d"), entity, x: pend.at[0], y: pend.at[1] };
        this.change((p) => p.devices.push(dev));
      } else if (pend.kind === "opening") {
        const w = this.plan.walls.find((x) => x.id === pend.wall);
        if (!w) return;
        const len = wallLength(w);
        const width = Math.min(len, Math.max(100, Math.round(num("width") * 10)));
        const o: FloorOpening = { id: newId("o"), wall: w.id, kind: s("kind") === "window" ? "window" : "door", width, offset: clampOpening(len, pend.offset, width) };
        this.change((p) => p.openings.push(o));
        this.selected = o.id;
      } else if (pend.kind === "cable") {
        const c: FloorCable = { id: newId("c"), kind: (s("kind") || "network") as FloorCable["kind"], label: s("label") || undefined,
          points: pend.points, from: s("from") || undefined, to: s("to") || undefined };
        this.change((p) => p.cables.push(c));
        this.selected = c.id;
      } else if (pend.kind === "measure") {
        const opt = (k: string) => (s(k) === "" ? undefined : Math.abs(num(k)) || undefined);
        const rssi = s("rssi") === "" ? undefined : -Math.abs(num("rssi")) || undefined;
        const m: FloorMeasurement = { id: newId("m"), x: Math.round(pend.at[0]), y: Math.round(pend.at[1]), rssi, down: opt("down"), up: opt("up"), ping: opt("ping"),
          ssid: s("ssid") || undefined, at: new Date().toISOString() };
        if (!m.rssi && !m.down && !m.up && !m.ping) return this.sdk.ui.toast(this.t("wifi.need_value"), "error");
        this.change((p) => p.measurements.push(m));
        this.selected = m.id;
        if (!this.heat) this.heat = m.down ? "down" : "rssi";
      } else if (pend.kind === "import") {
        const level = pend.result.levels[Number(s("level")) || 0];
        this.applyImport(level, pend.result.skipped);
      } else {
        const real = num("metres") * 1000;
        const measured = distance(pend.a, pend.b);
        this.change((p) => { p.imageWidth = calibrate(p.imageWidth || p.width, measured, real); });
        this.tool = "select";
      }
      this.pending = undefined;
    } catch (err) {
      this.sdk.ui.toast(failure(err, this.t), "error");
    } finally {
      this.busy = false;
    }
  };

  // ---- files ---------------------------------------------------------------

  private upload = async (e: Event) => {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file || !this.doc) return;
    this.busy = true;
    try {
      let info: FileInfo = await this.sdk.files.upload(file, { doc: this.doc.id });
      // PDFs become an image of their first page.
      if (info.mime === "application/pdf") info = await this.sdk.files.pageImage(info.id);
      this.change((p) => { p.image = info.id; p.imageWidth = p.width; });
      this.tool = "calibrate";
      this.sdk.ui.toast(this.t("plan.calibrate_hint"));
    } catch (err) {
      this.sdk.ui.toast(failure(err, this.t), "error");
    } finally {
      this.busy = false;
    }
  };

  /** Uploads photos and places them at a point (several side by side). */
  private async addPhotos(files: File[], at: Pt) {
    const images = files.filter((f) => isImage(f.type));
    if (!images.length || !this.doc) return;
    this.busy = true;
    try {
      const step = 40 * this.mmPerPx;
      for (const [i, file] of images.entries()) {
        const info = await this.sdk.files.upload(file, { doc: this.doc.id });
        const ph = { id: newId("f"), file: info.id, x: Math.round(at[0] + i * step), y: Math.round(at[1]), caption: file.name.replace(/\.[^.]+$/, "") };
        this.change((p) => p.photos.push(ph));
        this.selected = ph.id;
      }
    } catch (err) {
      this.sdk.ui.toast(failure(err, this.t), "error");
    } finally {
      this.busy = false;
    }
  }

  private onPhotoFile(e: Event) {
    const input = e.target as HTMLInputElement;
    const files = Array.from(input.files ?? []);
    input.value = "";
    if (this.photoAt) void this.addPhotos(files, this.photoAt);
  }

  private onDragOver(e: DragEvent) {
    if (!this.editable || !e.dataTransfer?.types.includes("Files")) return;
    e.preventDefault();
    this.dropping = true;
  }

  private onDragLeave() {
    this.dropping = false;
  }

  private onDrop(e: DragEvent) {
    if (!this.editable) return;
    e.preventDefault();
    this.dropping = false;
    void this.addPhotos(Array.from(e.dataTransfer?.files ?? []), this.toPlan(e));
  }

  private importFile = async (e: Event) => {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file) return;
    try {
      if (file.size > 50 << 20) throw new ImportError("plan.import_too_large");
      const result = parseImport(file.name, await file.text());
      if (result.levels.length > 1) this.pending = { kind: "import", result, name: file.name };
      else this.applyImport(result.levels[0], result.skipped);
    } catch (err) {
      this.sdk.ui.toast(err instanceof ImportError ? this.t(err.key as Key) : this.t("plan.import_invalid"), "error");
    }
  };

  private applyImport(level: ImportResult["levels"][number], skipped: number) {
    const t = this.t;
    const res = addImport(this.plan, level);
    if (res.plan.walls.length > 5000 || res.plan.rooms.length > 500) {
      this.sdk.ui.toast(t("plan.import_too_large"), "error");
      return;
    }
    this.commit(res.plan);
    this.fit();
    this.sdk.ui.toast(t("plan.imported", { walls: res.walls, rooms: res.rooms, openings: res.openings }) + (skipped ? ` ${t("plan.import_skipped", { count: skipped })}` : ""));
  }

  // ---- rendering ---------------------------------------------------------

  private drawGrid() {
    const lines = [];
    const step = 1000;
    for (let x = 0; x <= this.plan.width; x += step) lines.push(svg`<line class="grid" x1=${x} y1="0" x2=${x} y2=${this.plan.height} vector-effect="non-scaling-stroke"/>`);
    for (let y = 0; y <= this.plan.height; y += step) lines.push(svg`<line class="grid" x1="0" y1=${y} x2=${this.plan.width} y2=${y} vector-effect="non-scaling-stroke"/>`);
    return lines;
  }

  private drawOpening(o: FloorOpening, w: FloorWall) {
    const pts = (ps: Pt[]) => ps.map((q) => q.join(",")).join(" ");
    const [s, e] = openingSpan(w, o);
    const gap = wallOutline({ ...w, a: s, b: e, thickness: w.thickness + 4 });
    const len = wallLength(w) || 1;
    const [dx, dy] = [(w.b[0] - w.a[0]) / len, (w.b[1] - w.a[1]) / len];
    const n: Pt = [-dy, dx];
    const sel = this.editable && this.selected === o.id ? "sel" : "";
    if (o.kind === "door") {
      const leaf: Pt = [s[0] + n[0] * o.width, s[1] + n[1] * o.width];
      return svg`<g class="opening ${sel}" data-opening=${o.id}><title>${this.t("plan.door")}</title><polygon class="gap" points=${pts(gap)}/>
        <path class="leaf" d="M ${s[0]} ${s[1]} L ${leaf[0]} ${leaf[1]} A ${o.width} ${o.width} 0 0 0 ${e[0]} ${e[1]}"/></g>`;
    }
    const q = w.thickness / 4;
    return svg`<g class="opening ${sel}" data-opening=${o.id}><title>${this.t("plan.window")}</title><polygon class="gap" points=${pts(gap)}/>
      <line class="win" x1=${s[0] + n[0] * q} y1=${s[1] + n[1] * q} x2=${e[0] + n[0] * q} y2=${e[1] + n[1] * q}/>
      <line class="win" x1=${s[0] - n[0] * q} y1=${s[1] - n[1] * q} x2=${e[0] - n[0] * q} y2=${e[1] - n[1] * q}/></g>`;
  }

  private measureText(m: FloorMeasurement) {
    const parts = [m.rssi ? `${m.rssi} dBm` : "", m.down ? `↓ ${m.down} Mbit/s` : "", m.up ? `↑ ${m.up} Mbit/s` : "", m.ping ? `${m.ping} ms` : "", m.ssid ?? ""];
    return parts.filter(Boolean).join(" · ");
  }

  /** Where the heat map is drawn: the rooms, else the whole plan. */
  private heatBox() {
    const b = bounds({ ...this.plan, devices: [], photos: [] });
    return b ? { x: b.min[0], y: b.min[1], w: b.max[0] - b.min[0], h: b.max[1] - b.min[1] } : { x: 0, y: 0, w: this.plan.width, h: this.plan.height };
  }

  private heatPicker() {
    const t = this.t;
    return html`<label class="check">${this.icon("wifi", 14)} <select aria-label=${t("wifi.layer")} @change=${(e: Event) => (this.heat = (e.target as HTMLSelectElement).value as "" | Metric)}>
      <option value="" ?selected=${!this.heat}>${t("wifi.layer_off")}</option>
      <option value="rssi" ?selected=${this.heat === "rssi"}>${t("wifi.layer_rssi")}</option>
      <option value="down" ?selected=${this.heat === "down"}>${t("wifi.layer_down")}</option></select></label>`;
  }

  private roomSpeeds() {
    const t = this.t;
    const st = roomStats(this.plan.rooms, this.plan.measurements);
    if (!st.length) return "";
    const n = (v?: number, unit = "") => (v === undefined ? "–" : `${v}${unit}`);
    return html`<section class="speeds"><h3>${t("wifi.per_room")}</h3><table>
      <thead><tr><th>${t("plan.room_name")}</th><th>${t("wifi.rssi")}</th><th>${t("wifi.down")}</th><th>${t("wifi.up")}</th><th>${t("wifi.ping")}</th><th>${t("wifi.count")}</th></tr></thead>
      <tbody>${st.map((r) => html`<tr><td>${r.name}</td><td>${n(r.rssi, " dBm")}</td><td>${n(r.down)}</td><td>${n(r.up)}</td><td>${n(r.ping)}</td><td>${r.count}</td></tr>`)}</tbody></table></section>`;
  }

  private runSpeedTest = async (e: Event) => {
    const form = (e.target as HTMLElement).closest("form")!;
    try {
      const r = await speedTest((step) => (this.speed = step));
      for (const [k, v] of [["down", r.down], ["up", r.up], ["ping", r.ping]] as const) (form.elements.namedItem(k) as HTMLInputElement).value = String(v);
    } catch {
      this.sdk.ui.toast(this.t("wifi.test_failed"), "error");
    } finally {
      this.speed = "";
    }
  };

  private drawPlan() {
    const t = this.t;
    const p = this.plan;
    // Markers and labels keep about the same size on screen at every zoom.
    const unit = this.box.w / 42;
    const loc = this.loc;
    const pts = (ps: Pt[]) => ps.map((q) => q.join(",")).join(" ");
    const edit = this.editable;
    const sel = (id: string) => (edit && id === this.selected ? "sel" : "");
    const selRoom = edit ? p.rooms.find((r) => r.id === this.selected) : undefined;
    const selWall = edit ? p.walls.find((w) => w.id === this.selected) : undefined;
    const walls = new Map(p.walls.map((w) => [w.id, w]));
    const rooms = roomsLargestFirst(p.rooms);
    return svg`
      ${p.image && p.imageWidth ? svg`<image href=${this.sdk.files.url(p.image, "plan")} x="0" y="0" width=${p.imageWidth} opacity=".55"/>` : nothing}
      ${edit || !p.image ? this.drawGrid() : nothing}
      <g class=${p.walls.length ? "walls" : ""}>${rooms.map((r) => svg`<polygon data-room=${r.id} class="room c-${r.color || "gray"} ${r.entity && !edit ? "link" : ""} ${sel(r.id)}"
        points=${pts(r.points)}><title>${r.name}</title></polygon>`)}</g>
      ${p.walls.map((w) => svg`<polygon data-wall=${w.id} class="wall ${sel(w.id)}" points=${pts(wallOutline(w))}><title>${t("plan.wall")} · ${metres(wallLength(w), loc)}</title></polygon>`)}
      ${p.openings.map((o) => (walls.get(o.wall) ? this.drawOpening(o, walls.get(o.wall)!) : nothing))}
      ${this.heat ? svg`<g class="heat" aria-hidden="true">${heatGrid(p.measurements, this.heat, this.heatBox()).map((c) => svg`<rect x=${c.x} y=${c.y} width=${c.w} height=${c.h} fill=${heatColor(quality(this.heat as Metric, c.v))}/>`)}</g>` : nothing}
      ${rooms.map((r) => {
        const [x, y] = labelPoint(r.points);
        return svg`<text x=${x} y=${y} font-size=${unit * 0.75} text-anchor="middle" stroke-width=${unit * 0.15}>${r.name}</text>
          <text class="area" x=${x} y=${y + unit * 0.85} font-size=${unit * 0.55} text-anchor="middle" stroke-width=${unit * 0.12}>${areaM2(r.points).toLocaleString(numberLocale(loc))} m²</text>`;
      })}
      ${p.devices.map((d) => {
        const e = this.entity(d.entity);
        const k = this.kind(e?.kind ?? "");
        const r = unit * 0.55;
        const name = e?.name ?? d.entity;
        return svg`<g data-dev=${d.id} class="dev ${sel(d.id)}" role="link" aria-label=${name}>
          <title>${name}${e ? ` · ${this.kindName(e.kind)}` : ""}</title>
          <circle cx=${d.x} cy=${d.y} r=${r}/>
          <g transform="translate(${d.x - r * 0.62} ${d.y - r * 0.62}) scale(${(r * 1.24) / 24})">${this.markerIcon(d.id, kebab(k?.icon || "cpu"))}</g>
          <text x=${d.x} y=${d.y + r + unit * 0.6} font-size=${unit * 0.5} text-anchor="middle" stroke-width=${unit * 0.12}>${name}</text></g>`;
      })}
      ${this.heat || (edit && this.tool === "measure") ? p.measurements.map((m) => svg`<g data-measure=${m.id} class="meas ${sel(m.id)}" role="img" aria-label=${this.measureText(m)}>
          <title>${this.measureText(m)}</title><circle cx=${m.x} cy=${m.y} r=${unit * 0.22}/>
          <text x=${m.x} y=${m.y - unit * 0.35} font-size=${unit * 0.42} text-anchor="middle" stroke-width=${unit * 0.1}>${this.heat === "down" && m.down ? `${Math.round(m.down)}` : m.rssi ? `${m.rssi}` : m.down ? `${Math.round(m.down)}` : ""}</text></g>`) : nothing}
      ${p.photos.map((f) => {
        const r = unit * 0.45;
        return svg`<g data-photo=${f.id} class="photo ${sel(f.id)}" role="button" aria-label=${f.caption || t("plan.photo")}>
          <title>${f.caption || t("plan.photo")}</title>
          <circle cx=${f.x} cy=${f.y} r=${r}/>
          <g transform="translate(${f.x - r * 0.6} ${f.y - r * 0.6}) scale(${(r * 1.2) / 24})">${this.markerIcon(f.id, "camera")}</g></g>`;
      })}
      ${p.cables.map((c) => {
        const d = c.points.map((q, i) => `${i ? "L" : "M"}${q[0]} ${q[1]}`).join(" ");
        return svg`<g data-cable=${c.id}><title>${c.label || t(`plan.cable.${c.kind}` as Key)}</title>
          <path class="cable-hit" d=${d}/><path class="cable ${c.kind} ${sel(c.id)}" d=${d}/></g>`;
      })}
      ${edit && p.cables.some((c) => c.id === this.selected) ? p.cables.find((c) => c.id === this.selected)!.points.map((q, i) =>
        svg`<circle class="vertex" data-cvertex=${this.selected} data-index=${i} cx=${q[0]} cy=${q[1]} r=${unit * 0.2}/>`) : nothing}
      ${edit && this.tool === "cable" && this.cableChain.length ? svg`<path class="cable network" stroke-dasharray="6 4"
        d=${[...this.cableChain.map((q) => [q[0], q[1]] as Pt), ...(this.cursor ? [this.cursor] : [])].map((q, i) => `${i ? "L" : "M"}${q[0]} ${q[1]}`).join(" ")}/>
        ${this.cableChain.map((q) => svg`<circle class="vertex" cx=${q[0]} cy=${q[1]} r=${unit * 0.16}/>`)}` : nothing}
      ${this.pending?.kind === "cable" ? svg`<path class="cable network" stroke-dasharray="6 4" d=${this.pending.points.map((q, i) => `${i ? "L" : "M"}${q[0]} ${q[1]}`).join(" ")}/>` : nothing}
      ${selRoom ? selRoom.points.map((q, i) => svg`<circle class="vertex" data-vertex=${selRoom.id} data-index=${i} cx=${q[0]} cy=${q[1]} r=${unit * 0.22}/>`) : nothing}
      ${selWall ? (["a", "b"] as const).map((k) => svg`<circle class="vertex" data-end=${selWall.id} data-which=${k} cx=${selWall[k][0]} cy=${selWall[k][1]} r=${unit * 0.22}/>`) : nothing}
      ${edit && this.chain.length && this.tool === "room" ? svg`<polygon class="draft" points=${pts(this.cursor ? [...this.chain, this.cursor] : this.chain)}/>
        ${this.chain.map((q) => svg`<circle class="vertex" cx=${q[0]} cy=${q[1]} r=${unit * 0.18}/>`)}` : nothing}
      ${edit && this.chain.length && this.tool === "wall" && this.cursor ? svg`<polygon class="draft" points=${pts(wallOutline({ id: "", a: this.chain[0], b: this.cursor, thickness: this.wallThickness }))}/>
        <text x=${(this.chain[0][0] + this.cursor[0]) / 2} y=${(this.chain[0][1] + this.cursor[1]) / 2 - unit * 0.4} font-size=${unit * 0.5} text-anchor="middle" stroke-width=${unit * 0.12}>${metres(distance(this.chain[0], this.cursor), loc)}</text>` : nothing}
      ${edit && this.tool === "calibrate" && this.chain.length && this.cursor ? svg`<line class="measure" x1=${this.chain[0][0]} y1=${this.chain[0][1]} x2=${this.cursor[0]} y2=${this.cursor[1]}/>` : nothing}
      ${this.pending?.kind === "calibrate" ? svg`<line class="measure" x1=${this.pending.a[0]} y1=${this.pending.a[1]} x2=${this.pending.b[0]} y2=${this.pending.b[1]}/>` : nothing}
      ${this.pending?.kind === "room" ? svg`<polygon class="draft" points=${pts(this.pending.points)}/>` : nothing}
      ${this.pending?.kind === "device" ? svg`<circle class="vertex" cx=${this.pending.at[0]} cy=${this.pending.at[1]} r=${unit * 0.3}/>` : nothing}
      ${this.pending?.kind === "opening" ? (() => {
        const pend = this.pending;
        const w = walls.get(pend.wall);
        const at = w && onWall(w, [w.a[0] + ((w.b[0] - w.a[0]) * pend.offset) / (wallLength(w) || 1), w.a[1] + ((w.b[1] - w.a[1]) * pend.offset) / (wallLength(w) || 1)]).at;
        return at ? svg`<circle class="vertex" cx=${at[0]} cy=${at[1]} r=${unit * 0.3}/>` : nothing;
      })() : nothing}
      ${edit ? (this.peers ?? []).map((x) => {
        const c = peerCursor(x.cursor);
        if (!c) return nothing;
        const name = String(x.name ?? "");
        return svg`<g class="peer">
        <circle cx=${c[0]} cy=${c[1]} r=${unit * 0.18} fill=${x.color}/>
        <rect x=${c[0] + unit * 0.3} y=${c[1] - unit * 0.35} width=${unit * (0.6 + name.length * 0.3)} height=${unit * 0.7} rx=${unit * 0.15} fill=${x.color}/>
        <text x=${c[0] + unit * 0.6} y=${c[1] + unit * 0.17} font-size=${unit * 0.5}>${name}</text></g>`;
      }) : nothing}`;
  }

  private entryOptions(filter: (e: Entity) => boolean, current?: string) {
    const list = this.entities.filter(filter).sort((a, b) => a.name.localeCompare(b.name));
    return html`${list.map((e) => html`<option value=${e.slug} ?selected=${e.slug === current}>${e.name}${e.kind !== "room" ? ` · ${this.kindName(e.kind)}` : ""}</option>`)}`;
  }

  private colorPicker(current?: string, onPick?: (c: string) => void) {
    return html`<div class="swatches" role="radiogroup" aria-label=${this.t("plan.color")}>${ROOM_COLORS.map((c) => html`<button type="button" class="s-${c}" role="radio"
      aria-checked=${(current || "gray") === c ? "true" : "false"} aria-pressed=${(current || "gray") === c ? "true" : "false"} title=${this.t(`color.${c}` as Key)}
      @click=${() => { onPick?.(c); this.requestUpdate(); }}></button>`)}</div>`;
  }

  private formButtons(label = this.t("plan.add")) {
    return html`<div class="row"><button ?disabled=${this.busy}>${label}</button><button type="button" class="ghost" @click=${() => (this.pending = undefined)}>${this.t("common.cancel")}</button></div>`;
  }

  private formatDate(iso: string) {
    const d = new Date(iso);
    return Number.isNaN(d.getTime()) ? "" : d.toLocaleString(numberLocale(this.loc), { dateStyle: "medium", timeStyle: "short" });
  }

  private panel() {
    const t = this.t;
    const p = this.plan;
    const pend = this.pending;
    const loc = this.loc;
    if (pend?.kind === "room") {
      return html`<section><h3>${t("plan.new_room")}</h3>
        <form @submit=${this.submitPending} style="display:grid;gap:8px">
          <label class="field">${t("plan.room_name")}<input name="name" required autofocus></label>
          <label class="field">${t("plan.entry")}<select name="entity">
            <option value=${NEW}>${t("plan.new_entry")}</option><option value="">${t("plan.no_entry")}</option>${this.entryOptions((e) => e.kind === "room")}</select></label>
          ${this.colorPicker(this.pendingColor, (c) => (this.pendingColor = c))}<input type="hidden" name="color" .value=${this.pendingColor}>
          <p class="hint">${t("plan.area", { area: areaM2(pend.points) })}</p>
          ${this.formButtons()}
        </form></section>`;
    }
    if (pend?.kind === "device") {
      const room = roomAt(p, pend.at[0], pend.at[1]);
      return html`<section><h3>${t("plan.new_device")}</h3>
        <form @submit=${this.submitPending} style="display:grid;gap:8px">
          <label class="field">${t("plan.entry")}<select name="entity" autofocus @change=${(e: Event) => { this.newDevice = (e.target as HTMLSelectElement).value === NEW; this.requestUpdate(); }}>
            ${this.entryOptions((e) => e.kind !== "room" && e.kind !== "floor")}<option value=${NEW}>${t("plan.new_entry")}</option></select></label>
          ${this.newDevice || !this.entities.some((e) => e.kind !== "room" && e.kind !== "floor") ? html`
            <label class="field">${t("plan.device_name")}<input name="name" required></label>
            <label class="field">${t("plan.kind")}<select name="kind">${(this.model?.kinds ?? []).filter((k) => !["room", "floor"].includes(k.id))
              .map((k) => html`<option value=${k.id} ?selected=${k.id === "device"}>${this.kindName(k.id)}</option>`)}</select></label>` : ""}
          <p class="hint">${room ? t("plan.in_room", { room: room.name }) : t("plan.no_room")}</p>
          ${this.formButtons()}
        </form></section>`;
    }
    if (pend?.kind === "opening") {
      return html`<section><h3>${t("plan.new_opening")}</h3>
        <form @submit=${this.submitPending} style="display:grid;gap:8px">
          <label class="field">${t("plan.opening_kind")}<select name="kind" autofocus @change=${(e: Event) => {
            const w = (e.target as HTMLSelectElement).form!.elements.namedItem("width") as HTMLInputElement;
            w.value = String(((e.target as HTMLSelectElement).value === "window" ? WINDOW_WIDTH : DOOR_WIDTH) / 10);
          }}><option value="door">${t("plan.door")}</option><option value="window">${t("plan.window")}</option></select></label>
          <label class="field">${t("plan.width_cm")}<input name="width" type="number" min="10" step="1" required .value=${String(DOOR_WIDTH / 10)}></label>
          ${this.formButtons()}
        </form></section>`;
    }
    if (pend?.kind === "cable") {
      const near = (q: Pt3) => this.deviceNear([q[0], q[1]])?.entity ?? "";
      const [from, to] = [near(pend.points[0]), near(pend.points[pend.points.length - 1])];
      const ends = (cur: string) => html`<option value="">${t("plan.no_entry")}</option>${this.entryOptions((e) => e.kind !== "room" && e.kind !== "floor", cur)}`;
      return html`<section><h3>${t("plan.new_cable")}</h3>
        <form @submit=${this.submitPending} style="display:grid;gap:8px">
          <label class="field">${t("plan.cable_kind")}<select name="kind" autofocus>${CABLE_KINDS.map((k) => html`<option value=${k}>${t(`plan.cable.${k}` as Key)}</option>`)}</select></label>
          <label class="field">${t("plan.cable_label")}<input name="label" maxlength="200" placeholder="Patch 12"></label>
          <label class="field">${t("plan.cable_from")}<select name="from">${ends(from)}</select></label>
          <label class="field">${t("plan.cable_to")}<select name="to">${ends(to)}</select></label>
          <p class="hint">${t("plan.cable_link_hint")}</p>
          ${this.formButtons()}
        </form></section>`;
    }
    if (pend?.kind === "measure") {
      const room = roomAt(p, pend.at[0], pend.at[1]);
      return html`<section><h3>${t("wifi.new")}</h3>
        <form @submit=${this.submitPending} style="display:grid;gap:8px">
          <p class="hint">${room ? t("plan.in_room", { room: room.name }) : t("plan.no_room")}</p>
          <label class="field">${t("wifi.rssi")}<input name="rssi" inputmode="numeric" placeholder="-58" autofocus></label>
          <label class="field">${t("wifi.ssid")}<input name="ssid" maxlength="64"></label>
          <button type="button" class="ghost" ?disabled=${!!this.speed} @click=${this.runSpeedTest}>${this.icon("gauge", 14)} ${this.speed ? t(`wifi.step_${this.speed}` as Key) : t("wifi.run_test")}</button>
          <p class="hint">${t("wifi.test_hint")}</p>
          <div class="row"><label class="field">${t("wifi.down")}<input name="down" inputmode="decimal"></label><label class="field">${t("wifi.up")}<input name="up" inputmode="decimal"></label><label class="field">${t("wifi.ping")}<input name="ping" inputmode="decimal"></label></div>
          ${this.formButtons()}
        </form></section>`;
    }
    if (pend?.kind === "import") {
      return html`<section><h3>${t("plan.import")}</h3>
        <form @submit=${this.submitPending} style="display:grid;gap:8px">
          <p class="hint">${t("plan.import_levels", { name: pend.name })}</p>
          <label class="field">${t("plan.level")}<select name="level" autofocus>${pend.result.levels.map((l, i) => html`<option value=${i}>${l.name || t("plan.level_n", { n: i + 1 })} · ${t("plan.import_counts", { walls: l.walls.length, rooms: l.rooms.length })}</option>`)}</select></label>
          ${this.formButtons(t("plan.import"))}
        </form></section>`;
    }
    if (pend?.kind === "calibrate") {
      return html`<section><h3>${t("plan.calibrate")}</h3>
        <form @submit=${this.submitPending} style="display:grid;gap:8px">
          <label class="field">${t("plan.real_distance")}<input name="metres" inputmode="decimal" required pattern="[0-9]+([.,][0-9]+)?" autofocus placeholder="4,25"></label>
          ${this.formButtons(t("plan.apply"))}
        </form></section>`;
    }
    const meas = p.measurements.find((m) => m.id === this.selected);
    if (meas) {
      return html`<section><h3>${t("wifi.measurement")}</h3>
        <p>${this.measureText(meas)}</p>${meas.at ? html`<p class="hint">${this.formatDate(meas.at)}</p>` : ""}
        <button class="ghost danger" @click=${() => { this.change((q) => { q.measurements = q.measurements.filter((x) => x.id !== meas.id); }); this.selected = ""; }}>${this.icon("trash-2", 14)} ${t("common.delete")}</button></section>`;
    }
    const room = p.rooms.find((r) => r.id === this.selected);
    const dev = p.devices.find((d) => d.id === this.selected);
    const wall = p.walls.find((w) => w.id === this.selected);
    const opening = p.openings.find((o) => o.id === this.selected);
    const photo = p.photos.find((f) => f.id === this.selected);
    const remove = html`<button class="danger" @click=${this.removeSelected}>${this.icon("trash-2", 13)} ${t("plan.remove")}</button>`;
    if (room) {
      const set = (fn: (r: FloorRoom) => void) => this.change((q) => { const r = q.rooms.find((x) => x.id === room.id); if (r) fn(r); });
      return html`<section><h3>${t("plan.room")}</h3>
        <label class="field">${t("plan.room_name")}<input .value=${room.name} @change=${(e: Event) => set((r) => (r.name = (e.target as HTMLInputElement).value.trim()))}></label>
        <label class="field">${t("plan.entry")}<select @change=${(e: Event) => set((r) => (r.entity = (e.target as HTMLSelectElement).value || undefined))}>
          <option value="">${t("plan.no_entry")}</option>${this.entryOptions((e) => e.kind === "room", room.entity)}</select></label>
        ${this.colorPicker(room.color, (c) => set((r) => (r.color = c === "gray" ? undefined : c)))}
        <p class="hint">${t("plan.area", { area: areaM2(room.points) })} · ${t("plan.vertex_hint")}</p>
        <div class="row">${remove}</div></section>`;
    }
    if (wall) {
      const set = (fn: (w: FloorWall) => void) => this.change((q) => { const w = q.walls.find((x) => x.id === wall.id); if (w) fn(w); });
      return html`<section><h3>${t("plan.wall")} · ${metres(wallLength(wall), loc)}</h3>
        <div class="row">
          <label class="field" style="flex:1">${t("plan.thickness_cm")}<input type="number" min="1" max="200" step="0.5" .value=${String(wall.thickness / 10)}
            @change=${(e: Event) => set((w) => (w.thickness = Math.min(2000, Math.max(10, Math.round(Number((e.target as HTMLInputElement).value) * 10) || w.thickness))))}></label>
          <label class="field" style="flex:1">${t("plan.height_m")}<input type="number" min="0" max="100" step="0.05" .value=${wall.height ? String(wall.height / 1000) : ""} placeholder="–"
            @change=${(e: Event) => set((w) => { const h = Math.round(Number((e.target as HTMLInputElement).value) * 1000); if (h > 0) w.height = h; else delete w.height; })}></label>
        </div>
        <p class="hint">${t("plan.wall_hint")}</p>
        <div class="row">${remove}</div></section>`;
    }
    if (opening) {
      const w = p.walls.find((x) => x.id === opening.wall);
      const set = (fn: (o: FloorOpening) => void) => this.change((q) => { const o = q.openings.find((x) => x.id === opening.id); if (o) fn(o); });
      return html`<section><h3>${t(opening.kind === "door" ? "plan.door" : "plan.window")}</h3>
        <label class="field">${t("plan.opening_kind")}<select @change=${(e: Event) => set((o) => (o.kind = (e.target as HTMLSelectElement).value as "door" | "window"))}>
          <option value="door" ?selected=${opening.kind === "door"}>${t("plan.door")}</option><option value="window" ?selected=${opening.kind === "window"}>${t("plan.window")}</option></select></label>
        <label class="field">${t("plan.width_cm")}<input type="number" min="10" step="1" .value=${String(opening.width / 10)}
          @change=${(e: Event) => set((o) => {
            const len = w ? wallLength(w) : o.width;
            o.width = Math.min(len, Math.max(100, Math.round(Number((e.target as HTMLInputElement).value) * 10) || o.width));
            o.offset = clampOpening(len, o.offset, o.width);
          })}></label>
        <p class="hint">${t("plan.opening_hint")}</p>
        <div class="row">${remove}</div></section>`;
    }
    const cable = p.cables.find((c) => c.id === this.selected);
    if (cable) {
      const set = (fn: (c: FloorCable) => void) => this.change((q) => { const c = q.cables.find((x) => x.id === cable.id); if (c) fn(c); });
      const ends = (cur?: string) => html`<option value="">${t("plan.no_entry")}</option>${this.entryOptions((e) => e.kind !== "room" && e.kind !== "floor", cur)}`;
      const len = cable.points.slice(1).reduce((sum, q, i) => sum + Math.hypot(q[0] - cable.points[i][0], q[1] - cable.points[i][1], q[2] - cable.points[i][2]), 0);
      return html`<section><h3>${cable.label || t(`plan.cable.${cable.kind}` as Key)} · ${metres(len, loc)}</h3>
        <label class="field">${t("plan.cable_kind")}<select @change=${(e: Event) => set((c) => (c.kind = (e.target as HTMLSelectElement).value as FloorCable["kind"]))}>
          ${CABLE_KINDS.map((k) => html`<option value=${k} ?selected=${k === cable.kind}>${t(`plan.cable.${k}` as Key)}</option>`)}</select></label>
        <label class="field">${t("plan.cable_label")}<input .value=${cable.label ?? ""} maxlength="200" @change=${(e: Event) => set((c) => (c.label = (e.target as HTMLInputElement).value.trim() || undefined))}></label>
        <label class="field">${t("plan.cable_from")}<select @change=${(e: Event) => set((c) => (c.from = (e.target as HTMLSelectElement).value || undefined))}>${ends(cable.from)}</select></label>
        <label class="field">${t("plan.cable_to")}<select @change=${(e: Event) => set((c) => (c.to = (e.target as HTMLSelectElement).value || undefined))}>${ends(cable.to)}</select></label>
        <table><thead><tr><th>#</th><th>${t("plan.cable_height")}</th></tr></thead><tbody>${cable.points.map((q, i) => html`<tr><td>${i + 1}</td>
          <td><input type="number" step="5" style="max-width:110px" .value=${String(q[2] / 10)} aria-label=${t("plan.cable_height")}
            @change=${(e: Event) => set((c) => { if (c.points[i]) c.points[i] = [c.points[i][0], c.points[i][1], Math.round(Number((e.target as HTMLInputElement).value) * 10) || 0]; })}></td></tr>`)}</tbody></table>
        <p class="hint">${t("plan.cable_edit_hint")}</p>
        <div class="row">${remove}</div></section>`;
    }
    if (photo) {
      const url = this.sdk.files.url(photo.file, "photo");
      return html`<section><h3>${t("plan.photo")}</h3>
        <img src=${url} alt=${photo.caption ?? ""}>
        <label class="field">${t("plan.caption")}<input .value=${photo.caption ?? ""} maxlength="500"
          @change=${(e: Event) => this.change((q) => { const f = q.photos.find((x) => x.id === photo.id); if (f) f.caption = (e.target as HTMLInputElement).value.trim() || undefined; })}></label>
        <div class="row"><a class="btn ghost" href=${url} target="_blank" rel="noopener">${this.icon("external-link", 13)} ${t("plan.open_photo")}</a>${remove}</div></section>`;
    }
    if (dev) {
      const e = this.entity(dev.entity);
      const r = roomAt(p, dev.x, dev.y);
      return html`<section><h3>${e?.name ?? dev.entity}</h3>
        <p class="hint">${r ? t("plan.in_room", { room: r.name }) : t("plan.no_room")}</p>
        <div class="row"><a class="btn ghost" href=${this.project ? `/p/${this.project}/e/${dev.entity}` : "#"}
          @click=${(ev: MouseEvent) => follow(ev, () => this.open(`e/${dev.entity}`))}>${this.icon("external-link", 13)} ${t("plan.open_entry")}</a>${remove}</div></section>`;
    }
    const hints: Record<Tool, string> = {
      select: t("plan.hint_select"), room: t("plan.hint_room"), wall: t("plan.hint_wall"), opening: t("plan.hint_opening"),
      device: t("plan.hint_device"), photo: t("plan.hint_photo"), cable: t("plan.hint_cable"), measure: t("wifi.hint"), calibrate: t("plan.hint_calibrate"),
    };
    return html`<section><p class="hint">${hints[this.tool]}</p>
        ${this.tool === "wall" ? html`<label class="field">${t("plan.thickness_cm")}<input type="number" min="1" max="200" step="0.5" .value=${String(this.wallThickness / 10)}
          @change=${(e: Event) => (this.wallThickness = Math.min(2000, Math.max(10, Math.round(Number((e.target as HTMLInputElement).value) * 10) || WALL_THICKNESS)))}></label>` : ""}
        ${this.tool === "cable" ? html`<label class="field">${t("plan.cable_height")}<input type="number" step="5" min="-2000" max="10000" .value=${String(this.cableHeight / 10)}
          @change=${(e: Event) => (this.cableHeight = Math.round(Number((e.target as HTMLInputElement).value) * 10) || 0)}></label>
          <p class="hint">${t("plan.cable_height_hint")}</p>` : ""}</section>
      <section><h3>${t("plan.settings")}</h3>
        <div class="row">
          <label class="field" style="flex:1">${t("plan.width")}<input type="number" min="1" max="1000" step="0.5" .value=${String(p.width / 1000)}
            @change=${(e: Event) => this.change((q) => (q.width = Math.round(Number((e.target as HTMLInputElement).value) * 1000) || q.width))}></label>
          <label class="field" style="flex:1">${t("plan.height")}<input type="number" min="1" max="1000" step="0.5" .value=${String(p.height / 1000)}
            @change=${(e: Event) => this.change((q) => (q.height = Math.round(Number((e.target as HTMLInputElement).value) * 1000) || q.height))}></label>
        </div>
        <label class="field">${t("plan.floor")}<select @change=${(e: Event) => this.change((q) => (q.floor = (e.target as HTMLSelectElement).value || undefined))}>
          <option value="">${t("plan.no_entry")}</option>${this.entryOptions((e) => e.kind === "floor", p.floor)}</select></label>
        <label class="field">${t("plan.description")}<textarea maxlength="20000" .value=${p.description ?? ""}
          @change=${(e: Event) => this.change((q) => (q.description = (e.target as HTMLTextAreaElement).value.trim() || undefined))}></textarea></label>
        <label class="btn ghost" style="justify-self:start">${this.icon("image-up", 14)} ${p.image ? t("plan.replace_image") : t("plan.add_image")}
          <input type="file" accept="image/png,image/jpeg,image/webp,application/pdf" hidden @change=${this.upload}></label>
        ${p.image ? html`<button class="ghost" style="justify-self:start" @click=${() => this.change((q) => { q.image = undefined; q.imageWidth = undefined; })}>${t("plan.remove_image")}</button>` : ""}
        <label class="btn ghost" style="justify-self:start">${this.icon("import", 14)} ${t("plan.import")}
          <input type="file" accept=".dxf,.dwg,.ifc,.json" hidden @change=${this.importFile}></label>
        <p class="hint">${t("plan.import_hint")}</p>
      </section>`;
  }

  private legend() {
    const t = this.t;
    const p = this.plan;
    if (!p.rooms.length && !p.devices.length && !p.walls.length) return html`<p class="muted">${t("plan.empty")}</p>`;
    const loc = this.loc;
    const devicesIn = (r: FloorRoom) => p.devices.filter((d) => roomAt(p, d.x, d.y)?.id === r.id);
    const outside = p.devices.filter((d) => !roomAt(p, d.x, d.y));
    const name = (d: FloorDevice) => this.entity(d.entity)?.name ?? d.entity;
    return html`${p.rooms.length || p.devices.length ? html`<table>
      <thead><tr><th>${t("plan.room")}</th><th>${t("plan.area_head")}</th><th>${t("plan.devices")}</th></tr></thead>
      <tbody>${p.rooms.map((r) => html`<tr><td>${this.entryLink(r.entity, r.name || "–")}</td><td class="num">${areaM2(r.points).toLocaleString(numberLocale(loc))} m²</td>
        <td>${devicesIn(r).map((d, i) => html`${i ? ", " : ""}${this.entryLink(d.entity, name(d))}`)}</td></tr>`)}
      ${outside.length ? html`<tr><td class="muted">${t("plan.no_room")}</td><td></td><td>${outside.map((d, i) => html`${i ? ", " : ""}${this.entryLink(d.entity, name(d))}`)}</td></tr>` : ""}</tbody>
    </table>` : ""}
    <p class="hint" style="margin-top:6px">${t("plan.size", { w: metres(p.width, loc), h: metres(p.height, loc) })}${p.photos.length ? ` · ${t("plan.photo_count", { count: p.photos.length })}` : ""}</p>`;
  }

  private photoDialog() {
    const f = this.plan.photos.find((x) => x.id === this.photo);
    return html`<dialog class="photo" @close=${() => (this.photo = "")} @click=${(e: Event) => e.target === e.currentTarget && (e.currentTarget as HTMLDialogElement).close()}>
      ${f ? html`<img src=${this.sdk.files.url(f.file, "photo")} alt=${f.caption ?? ""}>
        <div class="row"><span>${f.caption ?? ""}</span><button class="ghost" autofocus @click=${(e: Event) => (e.target as HTMLElement).closest("dialog")!.close()}>${this.t("plan.close")}</button></div>` : ""}
    </dialog>`;
  }

  private toolbar() {
    const t = this.t;
    if (this.editable) {
      const tools: [Tool, string, string][] = [
        ["select", "mouse-pointer-2", t("plan.tool_select")], ["wall", "brick-wall", t("plan.tool_wall")], ["opening", "door-open", t("plan.tool_opening")],
        ["room", "pen-tool", t("plan.tool_room")], ["device", "map-pin", t("plan.tool_device")], ["photo", "camera", t("plan.tool_photo")],
        ["cable", "cable", t("plan.tool_cable")], ["measure", "wifi", t("wifi.tool")],
      ];
      if (this.plan.image) tools.push(["calibrate", "ruler", t("plan.tool_calibrate")]);
      return html`<div class="bar">
        <div class="tools" role="toolbar" aria-label=${t("plan.tools")}>${tools.map(([id, ic, label]) => html`<button aria-pressed=${this.tool === id ? "true" : "false"}
          title=${label} @click=${() => this.setTool(id)}>${this.icon(ic, 15)} ${label}</button>`)}</div>
        ${this.plan.measurements.length ? this.heatPicker() : ""}</div>`;
    }
    return html`<div class="bar">
      <div class="tools" role="group" aria-label=${t("plan3d.view")}>
        <button aria-pressed=${this.view3d ? "false" : "true"} @click=${() => this.show3d(false)}>${this.icon("land-plot", 15)} 2D</button>
        <button aria-pressed=${this.view3d ? "true" : "false"} ?disabled=${this.busy} @click=${() => this.show3d(true)}>${this.icon("box", 15)} 3D</button></div>
      ${!this.view3d && this.plan.measurements.length ? this.heatPicker() : ""}
      ${this.view3d ? html`<label class="check"><input type="checkbox" .checked=${this.cut} @change=${(e: Event) => (this.cut = (e.target as HTMLInputElement).checked)}> ${t("plan3d.cut")}</label>` : ""}
      ${this.view3d ? html`<button class="ghost icon" title=${t("plan.fit")} aria-label=${t("plan.fit")}
        @click=${() => this.renderRoot.querySelector<PhxPlan3D>("phx-floorplan-3d")?.resetView()}>${this.icon("maximize", 15)}</button>` : ""}
    </div>`;
  }

  render() {
    if (!this.sdk) return nothing;
    const t = this.t;
    const b = this.box;
    const edit = this.editable;
    return html`
      ${this.toolbar()}
      ${this.view3d && !edit ? html`<phx-floorplan-3d .sdk=${this.sdk} .project=${this.project} .plans=${this.plans3d()} .entities=${this.entities} .edges=${this.edges}
        .model=${this.model} .kindNames=${this.kindNames} .locale=${this.loc} ?cut=${this.cut}></phx-floorplan-3d>` : html`
      <div class="wrap ${edit ? `edit t-${this.tool}` : ""}" @keydown=${this.onKey} tabindex="-1">
        <div class="stage ${this.dropping ? "drop" : ""}" @dragover=${this.onDragOver} @dragleave=${this.onDragLeave} @drop=${this.onDrop}>
          <svg class="plan" viewBox="${b.x} ${b.y} ${b.w} ${b.h}" role="img" aria-label=${this.doc?.title ?? ""}
            @pointerdown=${this.onDown} @pointermove=${this.onMove} @pointerup=${this.onUp} @pointercancel=${this.onUp}
            @pointerleave=${this.onLeave} @dblclick=${this.onDblClick} @wheel=${this.onWheel}>
            <rect x="0" y="0" width=${this.plan.width} height=${this.plan.height} fill="none" stroke="var(--line)" vector-effect="non-scaling-stroke"/>
            ${this.drawPlan()}
          </svg>
          <div class="zoom">
            <button class="ghost" title=${t("plan.zoom_in")} aria-label=${t("plan.zoom_in")} @click=${() => this.zoom(0.8)}>${this.icon("zoom-in", 15)}</button>
            <button class="ghost" title=${t("plan.zoom_out")} aria-label=${t("plan.zoom_out")} @click=${() => this.zoom(1.25)}>${this.icon("zoom-out", 15)}</button>
            <button class="ghost" title=${t("plan.fit")} aria-label=${t("plan.fit")} @click=${() => this.fit()}>${this.icon("maximize", 15)}</button>
          </div>
        </div>
        ${edit ? html`<aside>${this.panel()}</aside>` : ""}
      </div>`}
      <input class="photo-file" type="file" accept="image/*" multiple hidden @change=${this.onPhotoFile}>
      ${edit ? "" : this.legend()}
      ${!edit && this.heat ? this.roomSpeeds() : ""}
      ${this.photoDialog()}`;
  }
}

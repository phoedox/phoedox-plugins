import { css, html, nothing, PhxElement } from "@phoedox/sdk";
import { fill, tr, type Texts } from "./texts";
import { mapSvg, type MapData, type MapPerson, type MapPicture } from "./origin-map";

type VB = { x: number; y: number; w: number; h: number };

/**
 * The origin map of the family tree block (view "map", ADR-0116): the
 * ancestors at their places, lines from the parents to the child in the
 * colour of the family line. Drag to move, Ctrl + wheel or pinch to zoom,
 * a place shows who comes from there. Places without coordinates can be
 * looked up in OpenStreetMap, one at a time.
 */
export class FamilyMap extends PhxElement {
  static properties = {
    root: {}, gens: { type: Number }, lines: { type: Number },
    data: { state: true }, sel: { state: true }, busy: { state: true }, failed: { state: true },
  };
  static styles = css`
    :host { display: block; position: relative; height: 100%; }
    .map { position: absolute; inset: 0; overflow: hidden; touch-action: none; cursor: grab; outline: none; background: var(--bg); }
    .map.drag { cursor: grabbing; }
    .map svg { width: 100%; height: 100%; display: block; }
    .map svg [data-place] { cursor: pointer; }
    .map svg [data-place].on { stroke: var(--fg); stroke-width: 3; }
    .top { position: absolute; left: 10px; top: 10px; right: 10px; display: flex; flex-wrap: wrap; gap: 8px; align-items: center; pointer-events: none; }
    .top > * { pointer-events: auto; }
    .seg { display: inline-flex; background: var(--surface2, var(--bg)); border: 1px solid var(--line); border-radius: 9px; padding: 2px; gap: 2px; }
    .seg button { border: 0; background: transparent; padding: 4px 10px; border-radius: 7px; color: var(--muted); font: inherit; font-size: 13px; cursor: pointer; }
    .seg button[aria-pressed="true"] { background: var(--surface); color: var(--fg); font-weight: 600; box-shadow: 0 1px 2px rgb(0 0 0 / .12); }
    .note { background: var(--surface); border: 1px solid var(--line); border-radius: 9px; padding: 6px 10px; font-size: 13px; display: flex; flex-wrap: wrap; gap: 4px 10px; align-items: center; max-width: 560px; }
    .note small { color: var(--muted); }
    .btn { border: 1px solid var(--line); background: var(--surface); color: var(--fg); border-radius: 8px; padding: 4px 10px; font: inherit; font-size: 13px; cursor: pointer; display: inline-flex; gap: 6px; align-items: center; }
    .btn:disabled { opacity: .6; cursor: default; }
    .zoom { position: absolute; right: 10px; bottom: 10px; display: grid; gap: 4px; }
    .ib { border: 1px solid var(--line); background: var(--surface); color: var(--fg); border-radius: 8px; width: 32px; height: 32px; display: grid; place-items: center; cursor: pointer; padding: 0; }
    @media (hover: hover) and (pointer: fine) { .btn:hover:not(:disabled), .ib:hover { background: var(--surface2, var(--bg)); } }
    aside { position: absolute; right: 54px; bottom: 10px; width: min(300px, calc(100% - 80px)); max-height: calc(100% - 70px); overflow: auto;
      background: var(--surface); border: 1px solid var(--line); border-radius: 12px; padding: 10px 12px; font-size: 13px; box-shadow: 0 4px 16px rgb(0 0 0 / .12); }
    aside header { display: flex; justify-content: space-between; align-items: start; gap: 8px; }
    aside h4 { margin: 0 0 2px; font-size: 15px; }
    aside header small { color: var(--muted); }
    aside header .ib { width: 26px; height: 26px; border: 0; }
    aside ul { list-style: none; margin: 8px 0 0; padding: 0; display: grid; gap: 4px; }
    aside li { display: flex; gap: 8px; align-items: baseline; }
    aside li i { width: 9px; height: 9px; border-radius: 50%; flex: none; transform: translateY(1px); }
    aside li a { color: var(--accent); cursor: pointer; text-decoration: none; }
    aside li small { color: var(--muted); }
    @media (hover: hover) and (pointer: fine) { aside li a:hover { text-decoration: underline; } }
    .attr { position: absolute; right: 54px; bottom: 6px; font-size: 11px; color: var(--muted); pointer-events: none; }
    .empty { position: absolute; inset: 0; display: grid; place-items: center; color: var(--muted); padding: 20px; text-align: center; pointer-events: none; }
    @media (max-width: 600px) { aside { right: 10px; bottom: 54px; width: calc(100% - 20px); max-height: 45%; } }
  `;

  declare root: string;
  declare gens: number;
  declare lines: number;
  declare data: MapData | null;
  declare sel: string | null;
  declare busy: string | null;
  declare failed: boolean;

  private seq = 0;
  private pic: MapPicture | null = null;
  private vb: VB | null = null;
  private full: VB | null = null;
  private ptrs = new Map<number, { x: number; y: number }>();
  private drag: { x: number; y: number; vb: VB; moved: boolean; target: Element } | null = null;
  private pinch: { d: number; vb: VB; cx: number; cy: number } | null = null;
  private stop = false;
  private aspect = 1.6;
  private ro = new ResizeObserver(([e]) => {
    const { width, height } = e.contentRect;
    if (!width || !height) return;
    // In steps, so that resizing does not redraw all the time.
    const a = Math.round((width / height) * 10) / 10;
    if (a !== this.aspect) { this.aspect = a; this.draw(); this.requestUpdate(); }
  });

  constructor() {
    super();
    this.root = "";
    this.gens = 8;
    this.lines = 2;
    this.data = null;
    this.sel = null;
    this.busy = null;
    this.failed = false;
  }

  private get t(): Texts { return tr(this.sdk); }
  private icon(name: string, size = 16) { return this.sdk.icons.render(name, size); }

  connectedCallback() {
    super.connectedCallback();
    this.ro.observe(this);
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    this.stop = true;
    this.ro.disconnect();
  }

  private draw() {
    if (!this.data) return;
    const t = this.t, d = this.data;
    this.pic = mapSvg(d, { aspect: this.aspect, texts: { you: d.name, line: (l) => fill(t.map_line, { name: l }) } });
  }

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has("root") || changed.has("gens") || changed.has("lines")) void this.load(changed.has("root"));
    if (changed.has("data")) this.draw();
  }

  /** Asks the backend for the map; a new person shows the whole map again. */
  async load(reset = true) {
    if (!this.root || !this.sdk) return;
    const n = ++this.seq;
    try {
      const d = await this.sdk.tool<MapData>("genealogy.map", { person: this.root, generations: Math.max(this.gens, 1), lines: this.lines, lang: this.sdk.ui.locale() });
      if (n !== this.seq) return;
      if (reset) { this.vb = null; this.sel = null; }
      this.failed = false;
      this.data = d;
    } catch {
      if (n === this.seq) this.failed = true;
    }
  }

  updated() {
    const svg = this.renderRoot.querySelector<SVGSVGElement>(".map svg");
    if (!svg || !this.pic) return;
    const { w, h } = this.pic;
    if (!this.full || this.full.w !== w || this.full.h !== h) this.vb = null;
    this.full = { x: 0, y: 0, w, h };
    this.vb ??= { ...this.full };
    this.apply();
    svg.setAttribute("preserveAspectRatio", "xMidYMid meet");
    for (const c of svg.querySelectorAll("[data-place]")) c.classList.toggle("on", c.getAttribute("data-place") === this.sel);
  }

  private apply() {
    const svg = this.renderRoot.querySelector<SVGSVGElement>(".map svg");
    if (svg && this.vb) svg.setAttribute("viewBox", `${this.vb.x} ${this.vb.y} ${this.vb.w} ${this.vb.h}`);
  }

  /** The point under the screen position in map units, with the scale. */
  private at(cx: number, cy: number, vb = this.vb!) {
    const r = this.renderRoot.querySelector(".map")!.getBoundingClientRect();
    const s = Math.max(vb.w / r.width, vb.h / r.height);
    const ox = (r.width * s - vb.w) / 2, oy = (r.height * s - vb.h) / 2;
    return { x: vb.x - ox + (cx - r.left) * s, y: vb.y - oy + (cy - r.top) * s, s };
  }

  zoomBy(f: number, cx?: number, cy?: number) {
    if (!this.vb || !this.full) return;
    const r = this.renderRoot.querySelector(".map")!.getBoundingClientRect();
    const p = this.at(cx ?? r.left + r.width / 2, cy ?? r.top + r.height / 2);
    // Between the whole map and a tenth of it.
    const w = Math.min(this.full.w * 1.5, Math.max(this.full.w / 12, this.vb.w / f));
    const k = w / this.vb.w;
    this.vb = { x: p.x - (p.x - this.vb.x) * k, y: p.y - (p.y - this.vb.y) * k, w, h: this.vb.h * k };
    this.apply();
  }

  fit() {
    if (!this.full) return;
    this.vb = { ...this.full };
    this.apply();
  }

  private onDown = (e: PointerEvent) => {
    if (!this.vb || (e.target as Element).closest("aside, .zoom, .top")) return;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    this.ptrs.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (this.ptrs.size === 2) {
      const [a, b] = [...this.ptrs.values()];
      this.pinch = { d: Math.hypot(a.x - b.x, a.y - b.y), vb: { ...this.vb }, cx: (a.x + b.x) / 2, cy: (a.y + b.y) / 2 };
      this.drag = null;
    } else this.drag = { x: e.clientX, y: e.clientY, vb: { ...this.vb }, moved: false, target: e.target as Element };
  };

  private onMove = (e: PointerEvent) => {
    if (!this.ptrs.has(e.pointerId)) return;
    this.ptrs.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (this.pinch && this.ptrs.size === 2) {
      const [a, b] = [...this.ptrs.values()];
      const d = Math.hypot(a.x - b.x, a.y - b.y);
      this.vb = { ...this.pinch.vb };
      this.zoomBy(d / this.pinch.d, this.pinch.cx, this.pinch.cy);
      return;
    }
    const g = this.drag;
    if (!g) return;
    if (!g.moved && Math.hypot(e.clientX - g.x, e.clientY - g.y) < 4) return;
    g.moved = true;
    this.renderRoot.querySelector(".map")!.classList.add("drag");
    const s = this.at(0, 0, g.vb).s;
    this.vb = { ...g.vb, x: g.vb.x - (e.clientX - g.x) * s, y: g.vb.y - (e.clientY - g.y) * s };
    this.apply();
  };

  private onUp = (e: PointerEvent) => {
    this.ptrs.delete(e.pointerId);
    this.renderRoot.querySelector(".map")?.classList.remove("drag");
    if (this.ptrs.size < 2) this.pinch = null;
    const g = this.drag;
    this.drag = null;
    if (g && !g.moved && e.type === "pointerup") {
      const hit = g.target.closest("[data-place]");
      this.sel = hit ? hit.getAttribute("data-place") : null;
    }
  };

  private onWheel = (e: WheelEvent) => {
    // Without Ctrl the page scrolls on, as in the tree.
    if (!e.ctrlKey && !e.metaKey && !document.fullscreenElement) return;
    e.preventDefault();
    this.zoomBy(Math.exp(-e.deltaY * 0.002), e.clientX, e.clientY);
  };

  private onKey = (e: KeyboardEvent) => {
    if (e.key === "+" || e.key === "=") this.zoomBy(1.25);
    else if (e.key === "-") this.zoomBy(1 / 1.25);
    else if (e.key === "0") this.fit();
    else if (e.key === "Escape" && this.sel) this.sel = null;
    else return;
    e.preventDefault();
  };

  /** Looks the places without coordinates up in OpenStreetMap, one per 1.1 s (Nominatim's limit). */
  private async geocode() {
    const d = this.data;
    if (!d || this.busy) return;
    const t = this.t, todo = [...d.missing];
    let found = 0;
    this.stop = false;
    for (let i = 0; i < todo.length && !this.stop; i++) {
      this.busy = fill(t.geocoding, { i: i + 1, n: todo.length });
      try {
        const r = await this.sdk.tool<{ found: boolean }>("genealogy.geocode", { place: todo[i].slug, lang: this.sdk.ui.locale() });
        if (r.found) found++;
      } catch {
        this.sdk.ui.toast(t.failed, "error");
        break;
      }
      if (i + 1 < todo.length) await new Promise((r) => setTimeout(r, 1100));
    }
    this.busy = null;
    this.sdk.ui.toast(fill(t.geocoded, { found, n: todo.length }));
    await this.load(false);
  }

  private panel() {
    const d = this.data, t = this.t;
    if (!d || !this.sel) return nothing;
    const pl = d.places.find((p) => p.slug === this.sel);
    if (!pl) return nothing;
    const color = this.pic?.places.find((p) => p.slug === pl.slug)?.color ?? "var(--muted)";
    const lineColor = (p: MapPerson) => (p.line < 0 ? "var(--fg)" : `var(--tc-${["blue", "orange", "green", "purple", "red", "yellow", "pink", "gray"][p.line % 8]})`);
    const people = d.people.filter((p) => p.place === pl.slug).sort((a, b) => a.gen - b.gen || a.name.localeCompare(b.name));
    const kind = (k?: string) => (k && k !== "birth" ? (t as unknown as Record<string, string>)[k] ?? k : "");
    return html`<aside aria-live="polite">
      <header><div><h4 style="border-left: 4px solid ${color}; padding-left: 6px">${pl.name}</h4>${pl.label && pl.label !== pl.name ? html`<small>${pl.label}</small>` : nothing}</div>
        <button class="ib" aria-label=${t.close} title=${t.close} @click=${() => (this.sel = null)}>${this.icon("x", 14)}</button></header>
      <ul>${people.map((p) => html`<li><i style="background:${lineColor(p)}"></i><span>
        <a title=${t.map_center} @click=${() => this.dispatchEvent(new CustomEvent("person", { detail: p.id }))}>${p.name}</a>
        ${p.life ? html` <small>${p.life}</small>` : nothing}${kind(p.kind) ? html` <small>· ${kind(p.kind)}</small>` : nothing}</span></li>`)}</ul>
      <p style="margin:8px 0 0"><a class="btn" style="text-decoration:none" @click=${() => this.sdk.ui.open(`e/${pl.slug}`)}>${this.icon("external-link", 13)} ${t.open}</a></p>
    </aside>`;
  }

  render() {
    const t = this.t, d = this.data;
    if (!d) return html`<div class="empty" role="status">${this.failed ? t.failed : t.loading}</div>`;
    const pic = this.pic!;
    const missing = d.missing.length;
    return html`<div class="map" tabindex="0" role="img" aria-label=${fill(t.map_label, { name: d.name, n: d.people.length, k: d.places.length })}
        @pointerdown=${this.onDown} @pointermove=${this.onMove} @pointerup=${this.onUp} @pointercancel=${this.onUp} @wheel=${this.onWheel} @keydown=${this.onKey}
        .innerHTML=${pic.svg}></div>
      ${d.places.length ? nothing : html`<div class="empty">${t.map_empty}</div>`}
      <div class="top">
        <span class="seg" role="group" aria-label=${t.map_colors}>${([[1, t.parents], [2, t.grandparents], [3, t.great_grandparents]] as const).map(([n, label]) =>
          html`<button aria-pressed=${this.lines === n} @click=${() => (this.lines = n)}>${label}</button>`)}</span>
        ${missing || d.noPlace ? html`<span class="note">
          ${missing ? html`<span>${fill(t.map_missing, { n: missing })}</span>
            <button class="btn" ?disabled=${!!this.busy} aria-busy=${this.busy ? "true" : "false"} @click=${() => this.geocode()}>${this.icon("map-pin", 13)} ${this.busy ?? t.geocode}</button>
            <small>${t.geocode_note}</small>` : nothing}
          ${d.noPlace ? html`<small>${fill(t.map_noplace, { n: d.noPlace })}</small>` : nothing}</span>` : nothing}
      </div>
      <div class="zoom">
        <button class="ib" aria-label=${t.zoom_in} title=${t.zoom_in} @click=${() => this.zoomBy(1.25)}>${this.icon("plus")}</button>
        <button class="ib" aria-label=${t.zoom_out} title=${t.zoom_out} @click=${() => this.zoomBy(1 / 1.25)}>${this.icon("minus")}</button>
        <button class="ib" aria-label=${t.fit} title=${t.fit} @click=${() => this.fit()}>${this.icon("maximize")}</button>
      </div>
      ${this.panel()}
      <span class="attr">${t.map_attr}</span>`;
  }
}

// The ```floorplan block, interactive (ADR-0086): a floor plan (or one room
// of it) in a page with the live status of its devices. The backend draws
// the picture (block_render, device groups <g id="dev-<slug>">); this element
// shows it with a heading link to the plan, makes the devices open their
// entries, lists them as chips and draws it again every minute while the
// page is visible.

import { css, html, nothing, PhxElement } from "@phoedox/sdk";
import { inside, normalizePlan, type FloorDevice, type FloorRoom, type Floorplan } from "./floorplan";
import { translator, type Key } from "./i18n";
import { base, follow } from "./styles";

const REFRESH = 60_000;

export interface PlanSpec { plan: string; room: string; title: string; devices: boolean }

const slugRe = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const keyRe = /^(plan|grundriss|room|raum|title|titel|devices|geraete|geräte)\s*:\s*(.*)$/i;

/** Reads a block source like the backend does (ParseBlock); undefined when it names no plan. */
export function parsePlanBlock(src: string): PlanSpec | undefined {
  const s: PlanSpec = { plan: "", room: "", title: "", devices: true };
  for (const raw of src.split("\n")) {
    const l = raw.trim();
    if (!l || l.startsWith("#")) continue;
    const m = keyRe.exec(l);
    if (!m) {
      if (slugRe.test(l) && !s.plan) s.plan = l;
      continue;
    }
    const v = m[2].trim();
    const k = m[1].toLowerCase();
    if (k === "plan" || k === "grundriss") { if (slugRe.test(v)) s.plan = v; }
    else if (k === "room" || k === "raum") s.room = v;
    else if (k === "title" || k === "titel") s.title = v;
    else s.devices = !/^(no|nein|false|off|0|aus)$/i.test(v);
  }
  return s.plan ? s : undefined;
}

/** The room a block names (by name, case-insensitive, or by its entry). */
export function findRoom(plan: Floorplan, name: string): FloorRoom | undefined {
  const n = name.trim().toLowerCase().replace(/^@/, "");
  return plan.rooms.find((r) => r.name.toLowerCase() === n) ?? plan.rooms.find((r) => r.entity === n);
}

/** The devices of the plan (or of one room), each entry once. */
export function planDevices(plan: Floorplan, room?: FloorRoom): FloorDevice[] {
  const seen = new Set<string>();
  return plan.devices.filter((d) => (!room || inside(d.x, d.y, room.points)) && !seen.has(d.entity) && !!seen.add(d.entity));
}

/** The live status behind a status colour of the backend's picture. */
export function statusOf(fill: string): "ok" | "warn" | "down" | "unknown" {
  if (/--good\b/.test(fill)) return "ok";
  if (/--(warn|signal)\b/.test(fill)) return "warn";
  if (/--bad\b/.test(fill)) return "down";
  return "unknown";
}

/** The slug of a device group's id ("dev-<slug>"). */
export const deviceSlug = (id: string | null | undefined) => (id && id.startsWith("dev-") && slugRe.test(id.slice(4)) ? id.slice(4) : "");

interface Shown { title: string; slug: string; devices: { slug: string; name: string; fill: string; status: string }[] }

class FloorplanBlock extends PhxElement {
  static properties = {
    source: { attribute: false }, svg: { attribute: false }, project: { attribute: false }, doc: { attribute: false },
    shown: { state: true }, problem: { state: true },
  };
  static styles = [base, css`
    :host { display: block; }
    h3 { margin: 0 0 8px; font-size: 15px; }
    h3 a { color: inherit; text-decoration: none; }
    @media (hover: hover) and (pointer: fine) { h3 a:hover { text-decoration: underline; } }
    .plan { border-radius: var(--radius, 8px); overflow: hidden; background: var(--surface); }
    .plan svg { display: block; max-height: min(60vh, 480px); margin: 0 auto; }
    .plan g[id^="dev-"] { cursor: pointer; }
    .plan g[id^="dev-"]:focus { outline: none; }
    .plan g[id^="dev-"]:focus-visible circle { stroke: var(--accent); }
    ul.devs { margin: 8px 0 0; padding: 0; list-style: none; display: flex; flex-wrap: wrap; gap: 6px; }
    ul.devs a { display: inline-flex; gap: 6px; align-items: center; padding: 3px 9px; border: 1px solid var(--line); border-radius: 999px; font-size: 12.5px; color: var(--fg); text-decoration: none; }
    ul.devs a i { width: 8px; height: 8px; border-radius: 50%; display: inline-block; }
    @media (hover: hover) and (pointer: fine) { ul.devs a:hover { background: var(--surface2); } }
    .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
  `];
  declare source: string;
  declare svg: string;
  declare project: string;
  declare doc: string;
  declare shown: Shown | null;
  declare problem: string;
  private seq = 0;
  private timer = 0;

  constructor() {
    super();
    this.source = "";
    this.svg = "";
    this.project = "";
    this.doc = "";
    this.shown = null;
    this.problem = "";
  }

  private get t() {
    return translator(this.sdk?.ui.locale());
  }

  connectedCallback() {
    super.connectedCallback();
    this.timer = window.setInterval(() => document.visibilityState === "visible" && void this.load(true), REFRESH);
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    clearInterval(this.timer);
  }

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has("source")) void this.load(!this.svg);
  }

  /** Reads the plan (heading, chips) and, with redraw, the backend's picture again. */
  private async load(redraw = false) {
    const spec = parsePlanBlock(this.source);
    if (!spec || !this.sdk) return;
    const n = ++this.seq;
    const t = this.t;
    let svg = this.svg;
    if (redraw) {
      try {
        const r = await this.sdk.blocks.render("floorplan", this.source);
        if (r.svg) svg = r.svg;
      } catch { /* keep the last picture */ }
    }
    let shown: Shown | null = null;
    let problem = "";
    try {
      const d = await this.sdk.docs.get(spec.plan);
      if (d.type !== "floorplan") problem = t("floorplan.not_plan", { plan: spec.plan });
      else {
        const plan = normalizePlan(d.content as Partial<Floorplan>);
        const room = spec.room ? findRoom(plan, spec.room) : undefined;
        if (spec.room && !room) problem = t("floorplan.no_room", { room: spec.room, plan: d.title });
        else {
          const info = this.deviceInfo(svg);
          shown = {
            title: spec.title || (room ? `${room.name} · ${d.title}` : d.title), slug: d.slug,
            devices: spec.devices ? planDevices(plan, room).map((dv) => {
              const i = info.get(dv.entity);
              return { slug: dv.entity, name: i?.name || dv.entity, fill: i?.fill || "var(--line)", status: statusOf(i?.fill ?? "") };
            }) : [],
          };
        }
      }
    } catch (e) {
      // Readers outside the project keep the server's picture without the rest.
      const status = (e as { status?: number } | null)?.status;
      problem = status === 404 ? t("floorplan.missing", { plan: spec.plan }) : status === 401 || status === 403 ? "" : this.svg ? "" : t("floorplan.failed");
    }
    if (n !== this.seq) return;
    // Without a picture and without a reason, say that it did not work (not "loading" for ever).
    if (!svg && !problem) problem = t("floorplan.failed");
    this.svg = svg;
    this.shown = shown;
    this.problem = problem;
  }

  /** Names and status colours of the devices in the backend's picture. */
  private deviceInfo(svg: string) {
    const out = new Map<string, { name: string; fill: string }>();
    if (!svg || typeof DOMParser === "undefined") return out;
    const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
    for (const g of Array.from(doc.querySelectorAll("g[id^='dev-']"))) {
      const slug = deviceSlug(g.getAttribute("id"));
      if (!slug) continue;
      const fill = /fill:\s*([^;]+)/.exec(g.querySelector("circle")?.getAttribute("style") ?? "")?.[1]?.trim() ?? "";
      // Only colour values (theme tokens) go into the chip's style.
      out.set(slug, { name: g.querySelector("title")?.textContent ?? "", fill: /^[a-z0-9(),\s#.-]+$/i.test(fill) ? fill : "" });
    }
    return out;
  }

  updated() {
    // The devices of the picture behave like links.
    for (const g of Array.from(this.renderRoot.querySelectorAll<SVGGElement>(".plan g[id^='dev-']"))) {
      if (!deviceSlug(g.id) || g.hasAttribute("tabindex")) continue;
      g.setAttribute("role", "link");
      g.setAttribute("tabindex", "0");
      g.setAttribute("aria-label", g.querySelector("title")?.textContent || deviceSlug(g.id));
    }
  }

  private href(path: string) {
    return this.project ? `/p/${this.project}/${path}` : "#";
  }

  private onPlan(e: Event) {
    const g = (e.target as Element).closest?.("g[id^='dev-']");
    const slug = deviceSlug(g?.id);
    if (!slug) return;
    if (e instanceof KeyboardEvent) {
      if (e.key !== "Enter" && e.key !== " ") return;
      e.preventDefault();
    } else if (e instanceof MouseEvent && (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey)) return;
    this.sdk.ui.open(`e/${slug}`);
  }

  render() {
    const t = this.t;
    const s = this.shown;
    const label = (st: string) => (st !== "unknown" ? html`<span class="sr"> (${t(`status.${st}` as Key)})</span>` : nothing);
    return html`
      ${s ? html`<h3><a href=${this.href(`d/${s.slug}`)} @click=${(e: MouseEvent) => follow(e, () => this.sdk.ui.open(`d/${s.slug}`))}>${s.title}</a></h3>` : nothing}
      ${this.problem ? html`<p class="muted">${this.problem}</p>` : nothing}
      ${this.svg ? html`<div class="plan" .innerHTML=${this.svg} @click=${this.onPlan} @keydown=${this.onPlan}></div>` : !this.problem ? html`<p class="muted">${t("floorplan.loading")}</p>` : nothing}
      ${s?.devices.length ? html`<ul class="devs" aria-label=${t("floorplan.devices")}>${s.devices.map((d) => html`<li>
        <a href=${this.href(`e/${d.slug}`)} @click=${(e: MouseEvent) => follow(e, () => this.sdk.ui.open(`e/${d.slug}`))}><i style=${`background:${d.fill}`} aria-hidden="true"></i>${d.name}${label(d.status)}</a></li>`)}</ul>` : nothing}`;
  }
}

export { FloorplanBlock };

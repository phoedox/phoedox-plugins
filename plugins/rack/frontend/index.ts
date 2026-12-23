import { css, definePlugin, html, nothing, PhxElement, type PhoedoxSdk } from "@phoedox/sdk";
import { deviceLabel, slotLabel, statusColor, textsFor, type Device, type Rack } from "./layout";

/**
 * The rack block, interactive (ADR-0087, moved from the core): the devices
 * mounted in a rack entry by height unit, each with its live status and a
 * link to its entry. The layout comes from the backend tool rack.layout
 * (backend/rack.go); it is fetched again every minute while the page is
 * visible. Without the tool (readers outside the project) the server's
 * picture stays.
 */

const REFRESH = 60_000;

class RackBlock extends PhxElement {
  static properties = { source: { attribute: false }, svg: { attribute: false }, project: { attribute: false }, rack: { state: true } };
  static styles = css`
    :host { display: block; }
    h3 { margin: 0 0 8px; font-size: 15px; display: flex; gap: 8px; align-items: baseline; flex-wrap: wrap; }
    h3 a { color: inherit; text-decoration: none; }
    @media (hover: hover) and (pointer: fine) { h3 a:hover { text-decoration: underline; } }
    .muted { color: var(--muted); font-size: 12.5px; font-weight: 400; }
    .wrap { display: grid; grid-template-columns: minmax(0, 380px) minmax(0, 1fr); gap: 16px; align-items: start; }
    .rack { border: 2px solid var(--muted); border-radius: calc(var(--radius, 8px) * 0.75); padding: 4px; background: var(--surface2, var(--surface)); display: grid; gap: 2px; margin: 0; list-style: none; }
    .slot { display: grid; grid-template-columns: 46px 1fr; min-height: 20px; font-size: 12.5px; }
    .u { color: var(--muted); font: 11px var(--font-mono, monospace); text-align: right; padding-right: 6px; align-self: center; white-space: nowrap; }
    .empty { border: 1px dashed var(--line); border-radius: calc(var(--radius, 8px) * 0.375); }
    a.dev { display: flex; gap: 6px; align-items: center; padding: 2px 8px; border-radius: calc(var(--radius, 8px) * 0.5); background: var(--surface); border-left: 4px solid var(--c);
      color: var(--fg); text-decoration: none; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
    a.dev.conflict { outline: 2px solid var(--bad, var(--tc-red)); }
    @media (hover: hover) and (pointer: fine) { a.dev:hover { background: var(--accent-soft, var(--surface2)); } }
    a:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
    .side ul { margin: 0; padding-left: 18px; font-size: 13px; }
    .side a { color: var(--accent); }
    .side p { margin: 0 0 6px; font-size: 13px; }
    .bad { color: var(--bad, var(--tc-red)); }
    .pic { overflow-x: auto; }
    @media (max-width: 700px) { .wrap { grid-template-columns: 1fr; } }
  `;
  declare source: string;
  declare svg: string;
  declare project: string;
  declare rack: Rack | null;
  private seq = 0;
  private timer = 0;

  constructor() {
    super();
    this.source = "";
    this.svg = "";
    this.project = "";
    this.rack = null;
  }

  connectedCallback() {
    super.connectedCallback();
    this.timer = window.setInterval(() => document.visibilityState === "visible" && void this.load(), REFRESH);
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    clearInterval(this.timer);
  }

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has("source")) void this.load();
  }

  private async load() {
    if (!this.source.trim() || !this.sdk) return;
    const n = ++this.seq;
    try {
      const r = await this.sdk.tool<Rack>("rack.layout", { source: this.source });
      if (n === this.seq) this.rack = r;
    } catch {
      /* readers outside the project keep the server's picture */
    }
  }

  private open(e: Event, slug: string) {
    e.preventDefault();
    this.sdk.ui.open(`e/${slug}`);
  }

  private href(slug: string) {
    return this.project ? `/p/${this.project}/e/${slug}` : "#";
  }

  render() {
    const r = this.rack;
    if (!r) return html`<div class="pic" .innerHTML=${this.svg}></div>`;
    const t = textsFor((this.sdk as PhoedoxSdk | undefined)?.ui.locale() ?? "en");
    if (r.missing) return html`<p class="muted">${t.missing(r.missing)}</p>`;
    const link = (d: Device, cls = "") => html`<a class=${cls} href=${this.href(d.slug)} title=${deviceLabel(d, t)} aria-label=${deviceLabel(d, t)}
      style=${`--c:${statusColor(d.status)}`} @click=${(e: Event) => this.open(e, d.slug)}>${d.name}</a>`;
    return html`<h3><a href=${this.href(r.slug)} @click=${(e: Event) => this.open(e, r.slug)}>${r.title || r.name}</a> <span class="muted">${t.units(r.units)}</span></h3>
      <div class="wrap">
        <ul class="rack" aria-label=${t.units(r.units)}>
          ${r.slots.map((s) => html`<li class="slot" style=${`min-height:${(s.top - s.bottom + 1) * 20 + (s.top - s.bottom) * 2}px`}>
            <span class="u">${slotLabel(s)}</span>
            ${s.device ? link(s.device, s.conflict ? "dev conflict" : "dev") : html`<span class="empty" aria-hidden="true"></span>`}
          </li>`)}
        </ul>
        <div class="side">
          ${r.conflicts.length ? html`<p class="bad" role="alert">${t.conflict}</p>` : nothing}
          ${r.unplaced.length ? html`<p class="muted">${t.unplaced(r.unplaced.length)}</p><ul>${r.unplaced.map((d) => html`<li>${link(d)}</li>`)}</ul>` : nothing}
          ${!r.devices ? html`<p class="muted">${t.empty}</p>` : nothing}
        </div>
      </div>`;
  }
}

export default definePlugin({
  elements: { "phx-rack": RackBlock },
  blocks: [{ id: "rack", element: "phx-rack", icon: "server" }],
});

import { PhxElement, css, html, nothing, type DocSummary } from "@phoedox/sdk";
import { formatDay, numberLocale, translator, type Key, type Translate } from "./i18n";
import { docMarkdown, esc, printDoc } from "./print";
import { wifiPayload } from "./wifi";

/** An entry of the overview (tool household.overview, backend/household.go). */
export interface Item {
  slug: string;
  name: string;
  kind: string;
  price?: number;
  purchaseDate?: string;
  warrantyUntil?: string;
  warrantyDays?: number;
  power?: number;
  standby?: number;
  hours?: number;
  kwh: number;
  cost: number;
}

/** The overview of a project. */
export interface Household { items: Item[]; value: number; kwh: number; cost: number; pricePerKwh: number; expiring: number }

/** Warranties ending within this many days are marked. */
const SOON = 60;

/** The CSS class of a warranty date: expired, ending soon or nothing. */
export const warrantyClass = (days: number | undefined) => (days === undefined ? "" : days < 0 ? "warn" : days <= SOON ? "soon" : "");

/** Pages that probably belong into the emergency folder. */
export const emergencyPage = (d: { category?: string; title: string }) => /notfall|emergency|übergabe|handover/i.test(`${d.category ?? ""} ${d.title}`);

const styles = css`
  :host { display: block; max-width: 1050px; margin: 0 auto; padding: 24px 16px 60px; color: var(--fg); font-family: var(--font-body); }
  *, *::before, *::after { box-sizing: border-box; }
  a { color: var(--link, var(--accent)); }
  h1, h2 { font-family: var(--font-display); line-height: 1.15; margin: 0; }
  h1 { font-size: 26px; margin-bottom: 16px; }
  h2 { font-size: 18px; margin: 28px 0 8px; display: flex; gap: 8px; align-items: center; }
  svg { display: inline-block; vertical-align: -3px; flex: none; }
  .muted { color: var(--muted); }
  .error { color: var(--bad); }
  button, .btn {
    font: inherit; font-weight: 600; font-size: 14px; display: inline-flex; align-items: center; gap: 6px;
    border-radius: var(--radius, 8px); padding: var(--ctl-py, 7px) 14px; border: 1px solid transparent; cursor: pointer; text-decoration: none;
    background: var(--btn-bg, var(--accent)); color: var(--btn-fg, var(--surface));
    transition: transform var(--dur-press) var(--ease-out), border-color var(--dur-fast) ease;
  }
  button:active, .btn:active { transform: scale(0.97); }
  button.ghost, .btn.ghost { background: var(--btn-ghost-bg, var(--surface)); color: var(--btn-ghost-fg, var(--fg)); border-color: var(--line); }
  button:disabled { opacity: 0.5; cursor: not-allowed; transform: none; }
  @media (hover: hover) and (pointer: fine) { button.ghost:hover, .btn.ghost:hover { border-color: var(--muted); } }
  :focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
  input, select {
    font: inherit; font-size: 14px; color: var(--fg); background: var(--input-bg, var(--surface));
    border: 1px solid var(--input-border, var(--line)); border-radius: var(--radius, 8px); padding: var(--input-py, 8px) 10px; width: 100%;
  }
  input[type="checkbox"] { width: auto; accent-color: var(--accent); margin: 0; }
  label { display: flex; flex-direction: column; gap: 4px; font-size: 13px; color: var(--muted); }
  .row { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
  .row select, .row input { width: auto; }
  .tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 10px; }
  .tile { border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.5); padding: 10px 14px; background: var(--surface); }
  .tile b { display: block; font-size: 22px; font-variant-numeric: tabular-nums; }
  .price { margin-top: 10px; }
  .table { overflow-x: auto; }
  table { border-collapse: collapse; width: 100%; font-size: 14px; }
  th, td { border-bottom: 1px solid var(--line); padding: 5px 8px; text-align: left; }
  th { color: var(--muted); font-weight: 600; font-size: 13px; }
  td.n, th.n { text-align: right; font-variant-numeric: tabular-nums; }
  .warn { color: var(--bad); font-weight: 600; }
  .soon { color: var(--warn, var(--accent)); font-weight: 600; }
  .pick { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 4px 12px; max-height: 220px; overflow: auto; border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 1.25); padding: 8px 10px; background: var(--surface); }
  .pick label { flex-direction: row; gap: 6px; align-items: center; font-size: 14px; color: var(--fg); }
  .links { font-size: 13.5px; display: grid; gap: 4px; margin-top: 8px; overflow-wrap: anywhere; }
  form.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 8px; align-items: end; }
  form.grid label.check { flex-direction: row; align-items: center; gap: 6px; padding-bottom: 10px; }
  .mt { margin-top: 8px; }
  @media (prefers-reduced-motion: reduce) { button:active, .btn:active { transform: none; } }
`;

/**
 * The Household tab (moved from the Phoedox core, ADR-0087): inventory and
 * warranties, power cost, temporary access for tradespeople, the printable
 * emergency folder and the guest Wi-Fi card.
 */
export class PhxHousehold extends PhxElement {
  static properties = { project: {}, h: { state: true }, failed: { state: true }, kinds: { state: true }, docs: { state: true }, links: { state: true }, busy: { state: true } };
  static styles = styles;
  project = "";
  h?: Household;
  failed = false;
  kinds = new Map<string, string>();
  docs: DocSummary[] = [];
  links: { title: string; url: string }[] = [];
  busy = false;
  private tCache?: [string, Translate];
  private icons = new Map<string, unknown>();

  private get locale() {
    return this.sdk?.ui.locale() ?? "en";
  }

  private get t(): Translate {
    const loc = this.locale;
    if (this.tCache?.[0] !== loc) this.tCache = [loc, translator(loc)];
    return this.tCache[1];
  }

  /** A Lucide icon (one element per place, since an SVG element can only be in one spot). */
  private icon(name: string, size: number, spot: string) {
    const key = `${spot}:${name}:${size}`;
    let el = this.icons.get(key);
    if (!el) this.icons.set(key, (el = this.sdk.icons.render(name, size)));
    return el;
  }

  connectedCallback() {
    super.connectedCallback();
    void this.load();
  }

  private async load() {
    const [h, docs] = await Promise.all([
      this.sdk.tool<Household>("household.overview", {}).catch(() => undefined),
      this.sdk.docs.list().catch(() => [] as DocSummary[]),
    ]);
    this.failed = !h;
    this.docs = (docs ?? []).filter((d) => d.type !== "board");
    if (!h) return;
    // Kind names in the reader's language, as the app shows them.
    const kinds = new Map<string, string>();
    await Promise.all([...new Set(h.items.map((it) => it.kind))].map(async (k) => kinds.set(k, await this.sdk.model.kindName(k).catch(() => k))));
    this.kinds = kinds;
    this.h = h;
  }

  private get projectRole() {
    return this.sdk?.project()?.role ?? "";
  }

  private money(v: number) {
    return new Intl.NumberFormat(numberLocale(this.locale), { style: "currency", currency: "EUR" }).format(v);
  }

  private number(v: number, digits = 2) {
    return new Intl.NumberFormat(numberLocale(this.locale), { maximumFractionDigits: digits }).format(v);
  }

  private error(err: unknown) {
    const text = (err as { text?: unknown })?.text;
    this.sdk.ui.toast(typeof text === "string" && text ? text : this.t("common.error"), "error");
  }

  private checked(form: HTMLFormElement) {
    return [...form.querySelectorAll<HTMLInputElement>("input[name=doc]:checked")].map((i) => i.value);
  }

  private docTitle(slug: string) {
    return this.docs.find((d) => d.slug === slug)?.title ?? slug;
  }

  private async grantAccess(e: Event) {
    e.preventDefault();
    const form = e.target as HTMLFormElement;
    const f = new FormData(form);
    const slugs = this.checked(form);
    if (!slugs.length) return this.sdk.ui.toast(this.t("house.pick_pages"), "error");
    this.busy = true;
    const out: { title: string; url: string }[] = [];
    try {
      for (const slug of slugs) {
        const l = await this.sdk.share.create(slug, { label: String(f.get("label") || this.t("house.access_label")), days: Number(f.get("days")) });
        out.push({ title: this.docTitle(slug), url: l.url });
      }
      this.sdk.ui.toast(this.t("house.access_done", { n: out.length }));
    } catch (err) {
      this.error(err);
    } finally {
      this.links = out;
      this.busy = false;
    }
  }

  private async printFolder(e: Event) {
    e.preventDefault();
    const slugs = this.checked(e.target as HTMLFormElement);
    if (!slugs.length) return this.sdk.ui.toast(this.t("house.pick_pages"), "error");
    const docs = await Promise.all(slugs.map((s) => this.sdk.docs.get(s).catch(() => undefined)));
    const parts = docs.flatMap((d) => (d ? [`<section><h1>${esc(d.title)}</h1>${this.sdk.ui.markdown(docMarkdown(d), d.id)}</section>`] : []));
    const t = this.t;
    const title = t("house.folder_title", { project: this.sdk.project()?.name ?? this.project });
    printDoc(title,
      `<section><h1>${esc(title)}</h1><p class="muted">${esc(t("house.folder_printed", { date: formatDay(new Date().toISOString(), this.locale) }))}</p><ol>${slugs.map((s) => `<li>${esc(this.docTitle(s))}</li>`).join("")}</ol></section>${parts.join("")}`,
      t("house.print"));
  }

  private async wifiCard(e: Event) {
    e.preventDefault();
    const f = new FormData(e.target as HTMLFormElement);
    const ssid = String(f.get("ssid") ?? "").trim(), pass = String(f.get("password") ?? ""), sec = String(f.get("security")), hidden = f.get("hidden") === "on";
    if (!ssid) return;
    const t = this.t;
    try {
      const svg = await this.sdk.qr(wifiPayload(ssid, pass, sec, hidden));
      printDoc(t("house.wifi_title"),
        `<div class="card"><h2>${esc(t("house.wifi_title"))}</h2>${svg}<p><b>${esc(t("house.wifi_ssid"))}:</b> ${esc(ssid)}${sec !== "nopass" ? `<br><b>${esc(t("house.wifi_password"))}:</b> ${esc(pass)}` : ""}</p><p class="muted">${esc(t("house.wifi_scan"))}</p></div>`,
        t("house.print"));
    } catch (err) {
      this.error(err);
    }
  }

  /** Opens an entry in the app; modified clicks keep the browser's own behaviour (new tab). */
  private follow(e: MouseEvent, slug: string) {
    if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    this.sdk.ui.open(`e/${slug}`);
  }

  private pagePicker(preselect: (d: DocSummary) => boolean) {
    if (!this.docs.length) return html`<p class="muted">${this.t("house.no_pages")}</p>`;
    return html`<div class="pick">${this.docs.map((d) => html`<label><input type="checkbox" name="doc" value=${d.slug} ?checked=${preselect(d)}> ${d.title}</label>`)}</div>`;
  }

  private warranty(it: Item) {
    if (!it.warrantyUntil) return nothing;
    const t = this.t, days = it.warrantyDays;
    const left = days !== undefined && days >= 0 && days <= SOON ? ` · ${t("house.days_left", { n: days })}` : "";
    const expired = days !== undefined && days < 0 ? ` · ${t("house.expired")}` : "";
    return html`<span class=${warrantyClass(days)}>${formatDay(it.warrantyUntil, this.locale)}${left}${expired}</span>`;
  }

  private overview() {
    const t = this.t, h = this.h;
    if (this.failed) return html`<p class="error">${t("house.failed")}</p>`;
    if (!h) return html`<p class="muted">${t("common.loading")}</p>`;
    const owner = this.projectRole === "owner";
    const head = (k: Key, cls = "") => html`<th class=${cls}>${t(k)}</th>`;
    return html`
      <div class="tiles">
        <div class="tile"><b>${this.money(h.value)}</b>${t("house.value")}</div>
        <div class="tile"><b>${this.number(Math.round(h.kwh), 0)} kWh</b>${t("house.kwh_year")}</div>
        <div class="tile"><b>${this.money(h.cost)}</b>${t("house.cost_year")}</div>
        <div class="tile"><b>${h.expiring}</b>${t("house.expiring")}</div>
      </div>
      <p class="row muted price">${t("house.price")} <b>${this.number(h.pricePerKwh, 4)} €/kWh</b>
        ${owner ? html`<span>${t("house.price_hint")}</span>
          <button class="ghost" @click=${() => this.sdk.ui.open("settings/integrations")}>${this.icon("settings", 14, "price")} ${t("house.price_open")}</button>` : nothing}</p>
      <h2>${this.icon("package", 17, "inventory")} ${t("house.inventory")}</h2>
      ${h.items.length ? html`<div class="table"><table><thead><tr>${head("common.name")}${head("common.kind")}${head("attr.price", "n")}${head("attr.purchase_date")}${head("attr.warranty_until")}<th class="n">kWh/${t("house.year")}</th>${head("house.cost_short", "n")}</tr></thead>
        <tbody>${h.items.map((it) => html`<tr>
          <td><a href="/p/${this.project}/e/${it.slug}" @click=${(e: MouseEvent) => this.follow(e, it.slug)}>${it.name}</a></td>
          <td>${this.kinds.get(it.kind) ?? it.kind}</td>
          <td class="n">${it.price ? this.money(it.price) : ""}</td>
          <td>${it.purchaseDate ? formatDay(it.purchaseDate, this.locale) : ""}</td>
          <td>${this.warranty(it)}</td>
          <td class="n">${it.kwh ? this.number(Math.round(it.kwh), 0) : ""}</td>
          <td class="n">${it.cost ? this.money(it.cost) : ""}</td></tr>`)}</tbody></table></div>`
        : html`<p class="muted">${t("house.empty")}</p>`}`;
  }

  render() {
    const t = this.t;
    const edit = this.projectRole === "owner" || this.projectRole === "editor";
    return html`
      <h1>${t("house.title")}</h1>
      ${this.overview()}

      ${edit ? html`<h2>${this.icon("key-round", 17, "access")} ${t("house.access")}</h2>
      <p class="muted">${t("house.access_hint")}</p>
      <form @submit=${this.grantAccess}>
        ${this.pagePicker((d) => d.type === "floorplan")}
        <div class="row mt"><input name="label" placeholder=${t("house.access_label")} aria-label=${t("house.access_who")}>
          <select name="days" aria-label=${t("house.access_days")}>${[1, 3, 7, 14, 30].map((d) => html`<option value=${d} ?selected=${d === 3}>${t("house.days", { n: d })}</option>`)}</select>
          <button ?disabled=${this.busy || !this.docs.length}>${this.icon("link", 14, "access")} ${t("house.access_create")}</button></div>
      </form>
      ${this.links.length ? html`<div class="links">${this.links.map((l) => html`<span>${l.title}: <a href=${l.url} target="_blank" rel="noopener">${l.url}</a></span>`)}</div>` : nothing}` : nothing}

      <h2>${this.icon("book-open-check", 17, "folder")} ${t("house.folder")}</h2>
      <p class="muted">${t("house.folder_hint")}</p>
      <form @submit=${this.printFolder}>${this.pagePicker(emergencyPage)}
        <button class="mt" ?disabled=${!this.docs.length}>${this.icon("file-text", 14, "folder")} ${t("house.folder_print")}</button></form>
      <p class="muted" style="margin-top:14px">${t("offline.hint")}</p>
      <a class="btn ghost" href=${`/api/v1/projects/${encodeURIComponent(this.project)}/offline`} download>${this.icon("hard-drive-download", 14, "offline")} ${t("offline.download")}</a>

      <h2>${this.icon("wifi", 17, "wifi")} ${t("house.wifi_title")}</h2>
      <p class="muted">${t("house.wifi_hint")}</p>
      <form class="grid" @submit=${this.wifiCard}>
        <label>${t("house.wifi_ssid")}<input name="ssid" required autocomplete="off"></label>
        <label>${t("house.wifi_password")}<input name="password" type="password" autocomplete="off"></label>
        <label>${t("house.wifi_security")}<select name="security"><option value="WPA">WPA/WPA2/WPA3</option><option value="WEP">WEP</option><option value="nopass">${t("house.wifi_open")}</option></select></label>
        <label class="check"><input type="checkbox" name="hidden"> ${t("house.wifi_hidden")}</label>
        <button>${this.icon("wifi", 14, "wifi-button")} ${t("house.wifi_create")}</button>
      </form>`;
  }
}

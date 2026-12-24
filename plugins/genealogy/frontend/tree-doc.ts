import { css, emitDocChange, html, nothing, PhxElement, type ModelAttr } from "@phoedox/sdk";
import type { FamilyTree } from "./family-tree";
import { fill, tr, type Texts } from "./texts";
import { toggleLists, type Side, type Spec, type View } from "./tree-model";

/** The content of a family tree document (ADR-0128), as the backend checks it. */
export interface TreeDocContent { root?: string; view?: View; generations?: number; side?: Side; open?: string[]; closed?: string[]; title?: string }
interface Person { slug: string; name: string; born?: string; life?: string; place?: string; surname?: string }
interface Source { slug: string; name: string; type?: string; repository?: string; reference?: string; date?: string; people: Person[] }
type Tab = "tree" | "people" | "map" | "sources";

/** The block text of the document's tree (or its origin map). */
export function docSource(c: TreeDocContent, root: string, map: boolean): string {
  if (map) return `@${root}\nview: map\ngenerations: ${c.generations ?? 4}`;
  const lines = [`@${root}`, `view: ${c.view ?? "family"}`, `generations: ${c.generations ?? 4}`];
  if (c.side) lines.push(`side: ${c.side}`);
  if (c.open?.length) lines.push(`open: ${c.open.join(", ")}`);
  if (c.closed?.length) lines.push(`closed: ${c.closed.join(", ")}`);
  if (c.title) lines.push(`title: ${c.title}`);
  return lines.join("\n");
}

/** A tree view of the familytree block as document content. */
export function contentOf(s: Spec, old: TreeDocContent): TreeDocContent {
  const { open, closed } = toggleLists(s.toggles);
  return { ...old, root: s.root, view: s.view === "map" ? old.view : s.view, generations: s.gens, side: s.side || undefined, open, closed };
}

/**
 * A family tree as its own document (ADR-0128): the tree of a start person,
 * everyone in the project's family tree, the origin map of the ancestors and
 * the sources, as tabs. Editors choose the start person and the view.
 */
export class FamilyTreeDoc extends PhxElement {
  static properties = {
    project: { attribute: false }, doc: { attribute: false }, content: { attribute: false }, editable: { type: Boolean },
    tab: { state: true }, people: { state: true }, sources: { state: true }, q: { state: true }, picked: { state: true },
  };
  static styles = css`
    :host { display: block; font-size: 14px; }
    select, input[type="search"] { font: inherit; font-size: 13.5px; color: var(--fg); background: var(--surface); border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 0.875); padding: 5px 8px; min-height: 32px; box-sizing: border-box; }
    select:focus-visible, input[type="search"]:focus-visible, button:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
    button.ghost { font: inherit; font-size: 13.5px; color: var(--fg); background: var(--surface); border: 1px solid var(--line); border-radius: calc(var(--radius, 8px) * 0.875); padding: 5px 10px; min-height: 32px; cursor: pointer; }
    @media (hover: hover) and (pointer: fine) { button.ghost:hover { background: color-mix(in srgb, var(--fg) 6%, var(--surface)); } }
    [role="tablist"] { display: flex; gap: 2px; border-bottom: 1px solid var(--line); margin-bottom: 12px; overflow-x: auto; }
    [role="tab"] { border: 0; border-bottom: 2px solid transparent; background: transparent; color: var(--muted); padding: 8px 12px; font: inherit; cursor: pointer; display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; border-radius: 0; }
    [role="tab"][aria-selected="true"] { color: var(--fg); border-bottom-color: var(--accent); font-weight: 600; }
    [role="tab"] .n { color: var(--muted); font-weight: 400; font-size: 12px; }
    .settings { display: flex; flex-wrap: wrap; gap: 8px 14px; align-items: center; margin: 0 0 10px; }
    .settings label { display: inline-flex; gap: 6px; align-items: center; color: var(--muted); margin: 0; }
    .settings select { width: auto; max-width: 240px; margin: 0; }
    .settings .keep { margin-left: auto; }
    .pick { border: 1px dashed var(--line); border-radius: calc(var(--radius, 8px) * 1.5); padding: 28px 20px; display: grid; gap: 10px; justify-items: start; }
    .pick h3 { margin: 0; font-size: 17px; }
    .pick p { margin: 0; color: var(--muted); }
    .pick select { width: min(420px, 100%); }
    .note { display: flex; gap: 8px; align-items: center; margin: 0 0 8px; color: var(--muted); font-size: 13px; }
    input[type="search"] { width: min(360px, 100%); margin: 0 0 10px; }
    .count { color: var(--muted); font-size: 13px; margin-left: 8px; }
    .letter { margin: 14px 0 4px; font-size: 12px; text-transform: uppercase; letter-spacing: .06em; color: var(--muted); }
    ul { list-style: none; margin: 0; padding: 0; }
    .people li { display: flex; gap: 10px; align-items: baseline; padding: 5px 0; border-bottom: 1px solid color-mix(in srgb, var(--line) 60%, transparent); flex-wrap: wrap; }
    .people .life, .people .place { color: var(--muted); font-size: 13px; }
    .people .go { margin-left: auto; padding: 2px 8px; font-size: 12.5px; min-height: 26px; }
    .sources li { padding: 10px 0; border-bottom: 1px solid color-mix(in srgb, var(--line) 60%, transparent); display: grid; gap: 4px; }
    .sources .meta { color: var(--muted); font-size: 13px; }
    .sources .who { display: flex; flex-wrap: wrap; gap: 4px 10px; font-size: 13px; }
    a { color: var(--accent); text-decoration: none; cursor: pointer; }
    @media (hover: hover) and (pointer: fine) { a:hover { text-decoration: underline; } }
    .empty { color: var(--muted); }
  `;
  declare project: string;
  declare doc: { id: string; slug: string; title: string } | null;
  declare content: TreeDocContent;
  declare editable: boolean;
  declare tab: Tab;
  declare people: Person[] | null;
  declare sources: Source[] | null;
  declare q: string;
  /** A person a reader opened from the people list (not saved). */
  declare picked: Person | null;
  private sourceType?: ModelAttr;

  constructor() {
    super();
    this.project = "";
    this.doc = null;
    this.content = {};
    this.editable = false;
    this.tab = "tree";
    this.people = null;
    this.sources = null;
    this.q = "";
    this.picked = null;
  }

  private get t(): Texts { return tr(this.sdk); }

  connectedCallback() {
    super.connectedCallback();
    void this.loadPeople();
  }

  private async loadPeople() {
    this.people = await this.sdk.tool<Person[]>("genealogy.people", { lang: this.sdk.ui.locale() }).catch(() => []);
  }

  private async loadSources() {
    if (this.sources) return;
    const [list, model] = await Promise.all([
      this.sdk.tool<Source[]>("genealogy.sources", { lang: this.sdk.ui.locale() }).catch(() => []),
      this.sdk.model.get().catch(() => null),
    ]);
    this.sourceType = model?.kinds.find((k) => k.id === "source")?.attrs.find((a) => a.name === "source_type");
    this.sources = list;
  }

  private save(c: TreeDocContent) {
    this.content = c;
    emitDocChange(this, c as Record<string, unknown>);
  }

  private set(change: Partial<TreeDocContent>) {
    const c = { ...this.content, ...change };
    // Branches opened for another start person do not fit the new one.
    if (change.root && change.root !== this.content.root) { delete c.open; delete c.closed; }
    this.save(c);
  }

  private show(tab: Tab) {
    this.tab = tab;
    if (tab === "sources") void this.loadSources();
  }

  private keepView() {
    const s = this.renderRoot.querySelector<FamilyTree>("phx-familytree")?.currentSpec();
    if (!s) return;
    this.picked = null;
    this.save(contentOf(s, this.content));
    this.sdk.ui.toast(this.t.doc_kept);
  }

  private onTabKey(e: KeyboardEvent) {
    const tabs: Tab[] = ["tree", "people", "map", "sources"];
    const i = tabs.indexOf(this.tab);
    const next = e.key === "ArrowRight" ? i + 1 : e.key === "ArrowLeft" ? i - 1 : -9;
    if (next === -9) return;
    e.preventDefault();
    this.show(tabs[(next + tabs.length) % tabs.length]);
    void this.updateComplete.then(() => this.renderRoot.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]')?.focus());
  }

  private personSelect(value: string, change: (slug: string) => void, label: string) {
    const ps = this.people ?? [];
    return html`<select aria-label=${label} @change=${(e: Event) => change((e.target as HTMLSelectElement).value)}>
      ${value ? nothing : html`<option value="" selected disabled>${this.t.doc_choose}</option>`}
      ${ps.map((p) => html`<option value=${p.slug} ?selected=${p.slug === value}>${p.name}${p.life ? ` (${p.life})` : ""}</option>`)}
    </select>`;
  }

  private settings() {
    const t = this.t, c = this.content;
    const views: [View, string][] = [["family", t.family], ["ancestors", t.ancestors], ["descendants", t.descendants]];
    const sides: [Side, string][] = [["", t.side_opt_both], ["mother", t.side_opt_mother], ["father", t.side_opt_father]];
    return html`<div class="settings">
      <label>${t.doc_start} ${this.personSelect(c.root ?? "", (root) => this.set({ root }), t.doc_start)}</label>
      <label>${t.view} <select @change=${(e: Event) => this.set({ view: (e.target as HTMLSelectElement).value as View })}>
        ${views.map(([v, l]) => html`<option value=${v} ?selected=${(c.view ?? "family") === v}>${l}</option>`)}</select></label>
      <label>${t.generations} <select @change=${(e: Event) => this.set({ generations: Number((e.target as HTMLSelectElement).value) })}>
        ${[1, 2, 3, 4, 5, 6, 7, 8].map((n) => html`<option value=${n} ?selected=${(c.generations ?? 4) === n}>${n}</option>`)}</select></label>
      <label>${t.doc_side} <select @change=${(e: Event) => this.set({ side: ((e.target as HTMLSelectElement).value || undefined) as Side })}>
        ${sides.map(([v, l]) => html`<option value=${v} ?selected=${(c.side ?? "") === v}>${l}</option>`)}</select></label>
      <button class="ghost keep" @click=${this.keepView}>${t.doc_keep}</button>
    </div>`;
  }

  private pick() {
    const t = this.t;
    if (!this.editable) return html`<p class="empty">${t.doc_no_root}</p>`;
    if (this.people && !this.people.length) return html`<div class="pick"><h3>${t.doc_pick}</h3><p>${t.doc_no_people}</p></div>`;
    return html`<div class="pick"><h3>${t.doc_pick}</h3><p>${t.doc_pick_hint}</p>
      ${this.personSelect("", (root) => this.set({ root }), t.doc_start)}</div>`;
  }

  private tree() {
    const c = this.content;
    if (!c.root) return this.pick();
    const f = this.picked;
    return html`${this.editable && !f ? this.settings() : nothing}
      ${f ? html`<p class="note">${f.name}<button class="ghost" @click=${() => (this.picked = null)}>${fill(this.t.doc_back, { name: this.nameOf(c.root) })}</button></p>` : nothing}
      <phx-familytree .sdk=${this.sdk} .project=${this.project} .source=${f ? `@${f.slug}\nview: family\ngenerations: ${c.generations ?? 4}` : docSource(c, c.root, false)}></phx-familytree>`;
  }

  private nameOf(slug: string) {
    return this.people?.find((p) => p.slug === slug)?.name ?? slug;
  }

  private peopleTab() {
    const t = this.t, ps = this.people;
    if (!ps) return html`<p class="empty">${t.loading}</p>`;
    if (!ps.length) return html`<p class="empty">${t.doc_no_people}</p>`;
    const words = this.q.toLowerCase().normalize("NFD").replace(/\p{M}/gu, "").split(/\s+/).filter(Boolean);
    const hay = (p: Person) => [p.name, p.life, p.place].join(" ").toLowerCase().normalize("NFD").replace(/\p{M}/gu, "");
    const shown = words.length ? ps.filter((p) => words.every((w) => hay(p).includes(w))) : ps;
    const groups = new Map<string, Person[]>();
    for (const p of shown) {
      const k = (p.surname || p.name).trim().charAt(0).toUpperCase() || "#";
      (groups.get(k) ?? groups.set(k, []).get(k)!).push(p);
    }
    return html`<input type="search" placeholder=${t.doc_search} aria-label=${t.doc_search} .value=${this.q} @input=${(e: Event) => (this.q = (e.target as HTMLInputElement).value)}>
      <span class="count">${shown.length === 1 ? t.doc_count_one : fill(t.doc_count, { n: shown.length })}</span>
      ${shown.length ? [...groups].map(([k, list]) => html`<h4 class="letter">${k}</h4><ul class="people">${list.map((p) => html`<li>
        <a @click=${() => this.sdk.ui.open(`e/${p.slug}`)}>${p.name}</a>
        ${p.life ? html`<span class="life">${p.life}</span>` : nothing}
        ${p.place ? html`<span class="place">${p.place}</span>` : nothing}
        <button class="ghost go" @click=${() => { this.picked = p; this.tab = "tree"; }}>${t.doc_in_tree}</button></li>`)}</ul>`)
      : html`<p class="empty">${t.doc_no_match}</p>`}`;
  }

  private sourcesTab() {
    const t = this.t, ss = this.sources;
    if (!ss) return html`<p class="empty">${t.loading}</p>`;
    if (!ss.length) return html`<p class="empty">${t.doc_no_sources}</p>`;
    const type = (v?: string) => (v ? this.sdk.model.formatValue(this.sourceType, v) : "");
    return html`<ul class="sources">${ss.map((s) => html`<li>
      <a @click=${() => this.sdk.ui.open(`e/${s.slug}`)}><b>${s.name}</b></a>
      <span class="meta">${[type(s.type), s.reference, s.repository, s.date].filter(Boolean).join(" · ")}</span>
      ${s.people.length ? html`<span class="who"><span class="meta">${t.doc_documents}:</span>${s.people.map((p) => html`<a @click=${() => this.sdk.ui.open(`e/${p.slug}`)}>${p.name}</a>`)}</span>` : nothing}
    </li>`)}</ul>`;
  }

  render() {
    const t = this.t, c = this.content ?? {};
    const tabs: [Tab, string, number | undefined][] = [
      ["tree", t.doc_tree, undefined], ["people", t.doc_people, this.people?.length], ["map", t.doc_map, undefined], ["sources", t.doc_sources, this.sources?.length],
    ];
    return html`<div role="tablist" aria-label=${this.doc?.title ?? t.tree} @keydown=${this.onTabKey}>
        ${tabs.map(([id, label, n]) => html`<button role="tab" id="tab-${id}" aria-controls="panel" aria-selected=${this.tab === id ? "true" : "false"} tabindex=${this.tab === id ? 0 : -1}
          @click=${() => this.show(id)}>${label}${n !== undefined ? html`<span class="n">${n}</span>` : nothing}</button>`)}
      </div>
      <div id="panel" role="tabpanel" aria-labelledby="tab-${this.tab}">
        ${this.tab === "tree" ? this.tree()
          : this.tab === "people" ? this.peopleTab()
          : this.tab === "map" ? (c.root ? html`<phx-familytree .sdk=${this.sdk} .project=${this.project} .source=${docSource(c, c.root, true)}></phx-familytree>` : this.pick())
          : this.sourcesTab()}
      </div>`;
  }
}


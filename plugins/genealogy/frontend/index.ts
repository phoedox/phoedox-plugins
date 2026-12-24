import { css, definePlugin, html, nothing, PhxElement, type PhoedoxSdk } from "@phoedox/sdk";
import { FamilyMap } from "./family-map";
import { FamilyTree } from "./family-tree";
import { tr } from "./texts";
import { FamilyTreeDoc } from "./tree-doc";

interface Item { label?: string; text: string; slug?: string; note?: string; rel?: "adopted" | "foster" | "step" }
interface Gap { kind: string; what: string; hint?: string }
interface CardData { slug: string; name: string; life?: string; living: boolean; events: Item[]; names?: Item[]; parents: Item[]; partners: Item[]; children: Item[]; siblings: Item[]; sources: Item[]; gaps: Gap[] }

/** On a relative's entry page: life events, family, sources, what is open, and their family tree. */
class RelativeCard extends PhxElement {
  static properties = { entity: {}, data: { state: true } };
  static styles = css`
    :host { display: block; font-size: 14px; }
    .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 14px 22px; }
    h4 { margin: 0 0 4px; font-size: 12px; text-transform: uppercase; letter-spacing: .04em; color: var(--muted); }
    ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 3px; }
    li .k { color: var(--muted); margin-right: 4px; }
    li .n { color: var(--muted); font-size: 12.5px; }
    a { color: var(--accent); text-decoration: none; cursor: pointer; }
    @media (hover: hover) and (pointer: fine) { a:hover { text-decoration: underline; } }
    .living { color: var(--muted); font-size: 13px; margin: 0 0 8px; }
    .gaps li { font-size: 13px; }
    .gaps .w { font-weight: 600; }
    .tree { margin-top: 14px; }
  `;
  declare entity: string;
  declare data: CardData | null;

  constructor() {
    super();
    this.entity = "";
    this.data = null;
  }

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has("entity") && this.entity) void this.load();
  }

  private async load() {
    try {
      this.data = await this.sdk.tool<CardData>("genealogy.person", { person: this.entity, format: "json", lang: this.sdk.ui.locale() });
    } catch {
      this.setAttribute("hidden", "");
    }
  }

  private link(it: Item) {
    return it.slug ? html`<a @click=${() => this.sdk.ui.open(`e/${it.slug}`)}>${it.text || it.note}</a>` : html`${it.text}`;
  }

  private list(title: string, items: Item[], label?: (it: Item) => string) {
    if (!items.length) return nothing;
    return html`<section><h4>${title}</h4><ul>${items.map((it) => html`<li>${label?.(it) ? html`<span class="k">${label(it)}</span>` : nothing}${this.link(it)}
      ${it.note && it.text ? html` <span class="n">${it.note}</span>` : nothing}</li>`)}</ul></section>`;
  }

  render() {
    const d = this.data;
    if (!d) return nothing;
    const t = tr(this.sdk);
    const ev = (it: Item) => (t as unknown as Record<string, string>)[it.label ?? ""] ?? it.label ?? "";
    const events = d.events.map((it) => (it.slug && it.label !== "parish" ? { ...it, text: it.text ? `${it.text} · ${it.note}` : it.note ?? "", note: "" } : it));
    return html`${d.living ? html`<p class="living">${t.living}</p>` : nothing}
      <div class="grid">
        ${events.length ? this.list(d.life || d.name, events, ev) : html`<p class="living">${t.nothing}</p>`}
        <div style="display:grid;gap:12px;align-content:start">
          ${this.list(t.names, d.names ?? [], (it) => t.name_kind[it.label ?? ""] ?? "")}
          ${this.list(t.parents, d.parents, (it) => (it.rel ? t.rel_parent[it.rel] : ""))}
          ${this.list(t.partners, d.partners)}
          ${this.list(t.children, d.children, (it) => (it.rel ? t.rel_child[it.rel] : ""))}
          ${this.list(t.siblings, d.siblings, (it) => (it.label === "half" ? t.half : ""))}
        </div>
        <div style="display:grid;gap:12px;align-content:start">
          ${this.list(t.sources, d.sources, (it) => (t as unknown as Record<string, string>)[it.label ?? ""] ?? it.label ?? "")}
          <section class="gaps"><h4>${t.open_points}</h4>${d.gaps.length
            ? html`<ul>${d.gaps.slice(0, 8).map((g) => html`<li><span class="w">${g.what}</span>${g.hint ? html` <span class="n">– ${g.hint}</span>` : nothing}</li>`)}</ul>`
            : html`<p class="living">${t.none_open}</p>`}</section>
        </div>
      </div>
      ${d.parents.length || d.children.length || d.siblings.length || d.partners.length
        ? html`<phx-familytree class="tree" compact .sdk=${this.sdk} .source=${`@${d.slug}\nview: family\ngenerations: 3`}></phx-familytree>`
        : nothing}`;
  }
}

/** GEDCOM export from the command palette; imports go through New → Import (ADR-0098). */
async function exportGedcom(sdk: PhoedoxSdk) {
  const t = tr(sdk);
  try {
    const text = await sdk.tool<string>("genealogy.export_gedcom", {});
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([text], { type: "text/plain;charset=utf-8" }));
    a.download = "family-tree.ged";
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 2000);
    sdk.ui.toast(t.exported);
  } catch {
    sdk.ui.toast(t.failed, "error");
  }
}

export default definePlugin({
  elements: { "phx-familytree": FamilyTree, "phx-familymap": FamilyMap, "phx-relative": RelativeCard, "phx-familytree-doc": FamilyTreeDoc },
  blocks: [{ id: "familytree", element: "phx-familytree", icon: "git-fork" }],
  views: { relative: "phx-relative" },
  onReady(sdk) {
    const t = tr(sdk);
    sdk.commands.add({ id: "genealogy.export", label: t.exportGed, run: () => exportGedcom(sdk) });
  },
});

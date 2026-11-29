import { css, definePlugin, html, nothing, PhxElement, type PhoedoxSdk } from "@phoedox/sdk";
import { textsFor, treeList, treeSVG, type Tree } from "./layout";

/**
 * The tree block, interactive (ADR-0087, moved from the core): an entry and
 * everything linked to it by one relation, top-down, each box with its live
 * status; a click opens the entry. The layout comes from the backend tool
 * tree.layout and is fetched again every minute while the page is visible.
 * Readers outside the project keep the server's picture.
 */

const REFRESH = 60_000;
const MAX = 300;

class TreeBlock extends PhxElement {
  static properties = { source: { attribute: false }, svg: { attribute: false }, project: { attribute: false }, tree: { state: true } };
  static styles = css`
    :host { display: block; }
    h3 { margin: 0 0 8px; font-size: 15px; }
    .tree { overflow: auto; max-height: 70vh; }
    .tree a rect:first-child { transition: stroke 150ms ease-out; }
    @media (hover: hover) and (pointer: fine) { .tree a:hover rect:first-child { stroke: var(--accent); } }
    .tree a:focus-visible { outline: none; }
    .tree a:focus-visible rect:first-child { stroke: var(--accent); stroke-width: 2.5px; }
    @media (prefers-reduced-motion: reduce) { .tree a rect:first-child { transition: none; } }
    .muted { color: var(--muted); font-size: 13px; margin: 6px 0 0; }
    .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
    .pic { overflow-x: auto; }
  `;
  declare source: string;
  declare svg: string;
  declare project: string;
  declare tree: Tree | null;
  private seq = 0;
  private timer = 0;

  constructor() {
    super();
    this.source = "";
    this.svg = "";
    this.project = "";
    this.tree = null;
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
      const t = await this.sdk.tool<Tree>("tree.layout", { source: this.source });
      if (n === this.seq) this.tree = t;
    } catch {
      /* readers outside the project keep the server's picture */
    }
  }

  private click(e: Event) {
    const a = (e.target as Element).closest?.("a[data-slug]");
    if (!a) return;
    e.preventDefault();
    this.sdk.ui.open(`e/${a.getAttribute("data-slug")}`);
  }

  render() {
    const tree = this.tree;
    if (!tree) return html`<div class="pic" .innerHTML=${this.svg}></div>`;
    const t = textsFor((this.sdk as PhoedoxSdk | undefined)?.ui.locale() ?? "en");
    const title = tree.title ? html`<h3>${tree.title}</h3>` : nothing;
    if (tree.missing) return html`${title}<p class="muted">${t.missing(tree.missing)}</p>`;
    // The picture is aria-hidden; the nested list below is what screen readers get.
    const pic = treeSVG(tree, this.project, t).replace("<svg ", '<svg aria-hidden="true" ');
    return html`${title}<div class="tree" @click=${this.click} .innerHTML=${pic}></div>
      ${tree.boxes.length <= 1 ? html`<p class="muted">${t.empty(tree.relation || "*")}</p>` : nothing}
      ${tree.truncated ? html`<p class="muted">${t.more(MAX)}</p>` : nothing}
      <div class="sr" .innerHTML=${treeList(tree, t)}></div>`;
  }
}

export default definePlugin({
  elements: { "phx-tree": TreeBlock },
  blocks: [{ id: "tree", element: "phx-tree", icon: "list-tree" }],
});

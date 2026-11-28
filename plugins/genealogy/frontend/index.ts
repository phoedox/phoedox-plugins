import { css, definePlugin, html, nothing, PhxElement, svg, type PhoedoxSdk } from "@phoedox/sdk";

/** Texts of the plugin in German and English. */
const texts = {
  en: {
    ancestors: "Ancestors", descendants: "Descendants", generations: "Generations", center: "Show this person's tree", open: "Open entry",
    living: "Probably living – hidden outside the project", birth: "Birth", baptism: "Baptism", parish: "Parish", occupation: "Occupation",
    residence: "Lived in", death: "Death", burial: "Burial", parents: "Parents", partners: "Partners", children: "Children", siblings: "Siblings",
    half: "half", sources: "Sources", open_points: "Still open", nothing: "Nothing recorded yet.", none_open: "Nothing open – well documented.",
    importGed: "Family tree: import GEDCOM file", exportGed: "Family tree: export GEDCOM file", importing: "Reading the file …",
    confirmImport: (n: number, c: number, l: number) => `${n} people in the file: ${c} new entries and ${l} relations. Import now?`,
    imported: (c: number, u: number) => `Imported: ${c} new, ${u} completed.`, exported: "GEDCOM file saved.", failed: "That did not work.",
    reviewed: "The project reviews changes: accept the suggestions, then import again for the relations.",
    more: "More relatives beyond this chart", certain: "certain", probable: "probable", uncertain: "uncertain",
  },
  de: {
    ancestors: "Vorfahren", descendants: "Nachkommen", generations: "Generationen", center: "Stammbaum dieser Person zeigen", open: "Eintrag öffnen",
    living: "Lebt vermutlich – außerhalb des Projekts verborgen", birth: "Geburt", baptism: "Taufe", parish: "Kirchengemeinde", occupation: "Beruf",
    residence: "Wohnort", death: "Tod", burial: "Beerdigung", parents: "Eltern", partners: "Partner", children: "Kinder", siblings: "Geschwister",
    half: "halb", sources: "Quellen", open_points: "Noch offen", nothing: "Noch nichts erfasst.", none_open: "Nichts offen – gut belegt.",
    importGed: "Stammbaum: GEDCOM-Datei importieren", exportGed: "Stammbaum: GEDCOM-Datei exportieren", importing: "Datei wird gelesen …",
    confirmImport: (n: number, c: number, l: number) => `${n} Personen in der Datei: ${c} neue Einträge und ${l} Beziehungen. Jetzt importieren?`,
    imported: (c: number, u: number) => `Importiert: ${c} neu, ${u} ergänzt.`, exported: "GEDCOM-Datei gespeichert.", failed: "Das hat nicht geklappt.",
    reviewed: "Das Projekt prüft Änderungen: Vorschläge annehmen, dann für die Beziehungen erneut importieren.",
    more: "Weitere Verwandte außerhalb dieses Ausschnitts", certain: "sicher", probable: "wahrscheinlich", uncertain: "unsicher",
  },
};
type Texts = (typeof texts)["en"];
const tr = (sdk: PhoedoxSdk | undefined): Texts => (sdk?.ui.locale().startsWith("de") ? texts.de : texts.en);

interface Box { slug?: string; x: number; y: number; w: number; h: number; name: string; born?: string; life?: string; place?: string; sex?: string; root?: boolean; anonymous?: boolean; more?: boolean }
interface Line { X1: number; Y1: number; X2: number; Y2: number; Partner?: boolean }
interface Chart { title?: string; view: string; width: number; height: number; boxes: Box[]; lines: Line[]; missing?: string }

const clip = (s: string, n: number) => (s.length > n ? `${s.slice(0, n - 1)}…` : s);

/** The source's person, view and generations (the block format of the backend). */
function readSpec(src: string) {
  let root = "", view = "ancestors", gens = 4, title = "";
  for (const raw of src.split("\n")) {
    const l = raw.trim();
    const m = /^([a-zäöü]+)\s*:\s*(.*)$/i.exec(l);
    if (!m) {
      const s = /^@?([a-z0-9]+(?:-[a-z0-9]+)*)$/.exec(l);
      if (s && !root) root = s[1];
      continue;
    }
    const [, k, v] = m;
    const key = k.toLowerCase();
    if (["person", "root", "start", "wurzel"].includes(key)) root = v.replace(/^@/, "").trim();
    else if (["view", "ansicht", "richtung"].includes(key)) view = /^(desc|nach)/i.test(v) ? "descendants" : "ancestors";
    else if (["generations", "generationen", "tiefe"].includes(key)) gens = Math.min(8, Math.max(1, Number(v) || 4));
    else if (["title", "titel"].includes(key)) title = v.trim();
  }
  return { root, view, gens, title };
}

const chartStyles = css`
  .bar { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; margin-bottom: 6px; font-size: 13px; }
  .seg { display: inline-flex; border: 1px solid var(--line); border-radius: 8px; overflow: hidden; }
  .seg button { border: 0; background: transparent; color: var(--fg); padding: 4px 10px; font: inherit; cursor: pointer; }
  .seg button[aria-pressed="true"] { background: var(--accent-soft, var(--surface2)); color: var(--fg); font-weight: 600; }
  .gens { display: inline-flex; align-items: center; gap: 4px; color: var(--muted); }
  .gens button { border: 1px solid var(--line); background: var(--surface); color: var(--fg); border-radius: 6px; width: 26px; height: 26px; cursor: pointer; font: inherit; }
  .pic { overflow: auto; max-height: 70vh; }
  .pic svg { display: block; }
  g.p { cursor: pointer; }
  g.p:focus-visible rect { outline: none; stroke: var(--accent); stroke-width: 3; }
  @media (hover: hover) and (pointer: fine) { g.p:hover rect { stroke: var(--accent); } }
`;

/** Draws a chart from the backend's layout; boxes open their entry or become the centre. */
function drawChart(ch: Chart, t: Texts, onPick: (b: Box, center: boolean) => void) {
  const top = ch.title ? 30 : 0;
  const w = Math.max(ch.width, 240), h = ch.height + top;
  const fill = (b: Box) => (b.anonymous ? ["var(--surface)", "var(--line)"] : b.sex === "male" ? ["var(--tb-blue)", "var(--tc-blue)"] : b.sex === "female" ? ["var(--tb-pink)", "var(--tc-pink)"] : ["var(--surface)", "var(--line)"]);
  return html`<svg viewBox="0 0 ${w} ${h}" width=${w} height=${h} role="img" aria-label=${ch.title || t[ch.view as "ancestors" | "descendants"]}
      style="font-family:var(--font-body,system-ui,sans-serif)">
    ${ch.title ? svg`<text x="12" y="20" style="font-size:15px;font-weight:600;fill:var(--fg)">${ch.title}</text>` : nothing}
    <g transform="translate(0,${top})">
      ${ch.lines.map((l) => l.Partner
        ? svg`<line x1=${l.X1} y1=${l.Y1} x2=${l.X2} y2=${l.Y2} style="stroke:var(--muted);stroke-width:1.5;stroke-dasharray:3 2"></line>`
        : svg`<path d="M${l.X1} ${l.Y1}V${(l.Y1 + l.Y2) / 2}H${l.X2}V${l.Y2}" style="fill:none;stroke:var(--line);stroke-width:1.5"></path>`)}
      ${ch.boxes.map((b) => {
        const [f, s] = fill(b);
        return svg`<g class=${b.slug ? "p" : ""} tabindex=${b.slug ? "0" : "-1"} role=${b.slug ? "button" : "img"} aria-label=${`${b.name} ${b.life ?? ""}`}
            @click=${(e: MouseEvent) => b.slug && onPick(b, !e.shiftKey && !e.metaKey && !e.ctrlKey && !b.root)}
            @keydown=${(e: KeyboardEvent) => { if (b.slug && (e.key === "Enter" || e.key === " ")) { e.preventDefault(); onPick(b, !b.root); } }}>
          <title>${b.anonymous ? t.living : b.root ? t.open : t.center}</title>
          <rect x=${b.x} y=${b.y} width=${b.w} height=${b.h} rx="8" style="fill:${f};stroke:${s};stroke-width:${b.root ? 2.5 : 1}"></rect>
          <text x=${b.x + 9} y=${b.y + 19} style="font-size:12.5px;font-weight:600;fill:var(--fg)">${clip(b.name, 25)}</text>
          ${[[b.born, "font-size:11.5px;fill:var(--muted)"], [b.life, "font-size:11.5px;fill:var(--fg)"], [b.place, "font-size:11px;fill:var(--muted)"]]
            .filter(([s]) => s).map(([s, st], i) => svg`<text x=${b.x + 9} y=${b.y + 19 + 15.5 * (i + 1)} style=${st}>${clip(s!, 27)}</text>`)}
          ${b.more ? svg`<text x=${b.x + b.w - 14} y=${ch.view === "descendants" ? b.y + b.h - 6 : b.y + 16} style="font-size:12px;fill:var(--muted)"><title>${t.more}</title>+</text>` : nothing}
        </g>`;
      })}
    </g></svg>`;
}

/**
 * The ```familytree block: the server's picture first, then an interactive chart.
 * Ancestors or descendants and the number of generations switch in place; a click on a
 * person shows their tree, a click on the person in the centre opens the entry.
 */
class FamilyTree extends PhxElement {
  static properties = { source: { attribute: false }, svg: { attribute: false }, project: { attribute: false }, chart: { state: true }, view: { state: true }, gens: { state: true }, root: { state: true } };
  static styles = [chartStyles, css`:host { display: block; }`];
  declare source: string;
  declare svg: string;
  declare project: string;
  declare chart: Chart | null;
  declare view: string;
  declare gens: number;
  declare root: string;
  private heading = "";
  private seq = 0;

  constructor() {
    super();
    this.source = "";
    this.svg = "";
    this.project = "";
    this.chart = null;
    this.view = "ancestors";
    this.gens = 4;
    this.root = "";
  }

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has("source")) {
      const s = readSpec(this.source);
      this.root = s.root;
      this.view = s.view;
      this.gens = s.gens;
      this.heading = s.title;
      void this.load();
    }
  }

  private async load() {
    if (!this.root || !this.sdk) return;
    const n = ++this.seq;
    try {
      const ch = await this.sdk.tool<Chart>("genealogy.chart", { person: this.root, view: this.view, generations: this.gens, lang: this.sdk.ui.locale(), title: this.heading });
      if (n === this.seq && !ch.missing) this.chart = ch;
    } catch {
      /* readers outside the project keep the server's picture */
    }
  }

  private set(view: string, gens: number) {
    this.view = view;
    this.gens = Math.min(8, Math.max(1, gens));
    void this.load();
  }

  private pick(b: Box, center: boolean) {
    if (center && b.slug) {
      this.root = b.slug;
      void this.load();
    } else if (b.slug) this.sdk.ui.open(`e/${b.slug}`);
  }

  render() {
    const t = tr(this.sdk);
    if (!this.chart) return html`<div class="pic" .innerHTML=${this.svg}></div>`;
    return html`<div class="bar">
        <span class="seg" role="group">${(["ancestors", "descendants"] as const).map((v) => html`<button aria-pressed=${this.view === v} @click=${() => this.set(v, this.gens)}>${t[v]}</button>`)}</span>
        <span class="gens">${t.generations}
          <button aria-label="−" @click=${() => this.set(this.view, this.gens - 1)}>−</button><strong>${this.gens}</strong>
          <button aria-label="+" @click=${() => this.set(this.view, this.gens + 1)}>+</button></span>
      </div>
      <div class="pic">${drawChart(this.chart, t, (b, c) => this.pick(b, c))}</div>`;
  }
}

interface Item { label?: string; text: string; slug?: string; note?: string }
interface Gap { kind: string; what: string; hint?: string }
interface CardData { slug: string; name: string; life?: string; living: boolean; events: Item[]; parents: Item[]; partners: Item[]; children: Item[]; siblings: Item[]; sources: Item[]; gaps: Gap[] }

/** On a relative's entry page: life events, family, sources, what is open, and the ancestors. */
class RelativeCard extends PhxElement {
  static properties = { entity: {}, data: { state: true }, chart: { state: true } };
  static styles = [chartStyles, css`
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
  `];
  declare entity: string;
  declare data: CardData | null;
  declare chart: Chart | null;

  constructor() {
    super();
    this.entity = "";
    this.data = null;
    this.chart = null;
  }

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has("entity") && this.entity) void this.load();
  }

  private async load() {
    try {
      this.data = await this.sdk.tool<CardData>("genealogy.person", { person: this.entity, format: "json", lang: this.sdk.ui.locale() });
      const ch = await this.sdk.tool<Chart>("genealogy.chart", { person: this.entity, view: "ancestors", generations: 3, lang: this.sdk.ui.locale() });
      this.chart = ch.boxes.length > 1 ? ch : null;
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
          ${this.list(t.parents, d.parents)}
          ${this.list(t.partners, d.partners)}
          ${this.list(t.children, d.children)}
          ${this.list(t.siblings, d.siblings, (it) => (it.label === "half" ? t.half : ""))}
        </div>
        <div style="display:grid;gap:12px;align-content:start">
          ${this.list(t.sources, d.sources, (it) => (t as unknown as Record<string, string>)[it.label ?? ""] ?? it.label ?? "")}
          <section class="gaps"><h4>${t.open_points}</h4>${d.gaps.length
            ? html`<ul>${d.gaps.slice(0, 8).map((g) => html`<li><span class="w">${g.what}</span>${g.hint ? html` <span class="n">– ${g.hint}</span>` : nothing}</li>`)}</ul>`
            : html`<p class="living">${t.none_open}</p>`}</section>
        </div>
      </div>
      ${this.chart ? html`<div class="tree pic">${drawChart(this.chart, t, (b) => b.slug && b.slug !== this.entity && this.sdk.ui.open(`e/${b.slug}`))}</div>` : nothing}`;
  }
}

/** GEDCOM import and export from the command palette. */
async function importGedcom(sdk: PhoedoxSdk) {
  const t = tr(sdk);
  const input = document.createElement("input");
  input.type = "file";
  input.accept = ".ged,.gedcom,text/plain";
  input.onchange = async () => {
    const file = input.files?.[0];
    if (!file) return;
    try {
      sdk.ui.toast(t.importing);
      const gedcom = await file.text();
      const dry = await sdk.tool<{ people: number; created: number; links: number }>("genealogy.import_gedcom", { gedcom, source_title: file.name, dry_run: true });
      if (!confirm(t.confirmImport(dry.people, dry.created, dry.links))) return;
      const r = await sdk.tool<{ created?: string[]; updated?: string[]; suggestions?: number }>("genealogy.import_gedcom", { gedcom, source_title: file.name });
      sdk.ui.toast(r.suggestions ? t.reviewed : t.imported(r.created?.length ?? 0, r.updated?.length ?? 0));
    } catch {
      sdk.ui.toast(t.failed, "error");
    }
  };
  input.click();
}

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
  elements: { "phx-familytree": FamilyTree, "phx-relative": RelativeCard },
  blocks: [{ id: "familytree", element: "phx-familytree", icon: "git-fork" }],
  views: { relative: "phx-relative" },
  onReady(sdk) {
    const t = tr(sdk);
    sdk.commands.add({ id: "genealogy.import", label: t.importGed, run: () => importGedcom(sdk) });
    sdk.commands.add({ id: "genealogy.export", label: t.exportGed, run: () => exportGedcom(sdk) });
  },
});

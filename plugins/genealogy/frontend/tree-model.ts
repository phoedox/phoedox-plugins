// The family tree chart without the DOM: the block format, branches, link
// paths and handles. Sizes and rules match backend/chart.go (ADR-0114).

export const W = 176, H = 60, PG = 12, RH = 120;

export type View = "family" | "ancestors" | "descendants" | "map";
export type Branch = "parents" | "siblings" | "children";
export interface Handle {
  act: "up" | "sibs" | "down" | "tree"; open?: boolean; n?: number;
  /** Sideways shift: a couple's children handle sits between the partners. */
  dx?: number;
}
export interface Box {
  id: string; slug?: string; x: number; y: number; w: number; h: number; name: string; born?: string; life?: string; place?: string;
  sex?: string; root?: boolean; anonymous?: boolean; role: "focus" | "line" | "sib" | "desc" | "partner"; side?: string; half?: boolean; handles?: Handle[];
  /** Adopted, foster or step child of the parents shown above. */
  rel?: Rel;
  /** How a sibling is related, as recorded (half also sets half). */
  sib?: "half" | "step" | "foster";
  /** With details (print): events with full date and place, the occupation. */
  facts?: Fact[];
}
/** A printed detail; on a partner link the wedding. */
export interface Fact { k: "birth" | "baptism" | "death" | "burial" | "occupation" | "wedding"; date?: string; place?: string; text?: string }
export type Rel = "adopted" | "foster" | "step";
export interface Link {
  /** k: on a child line how the child is related; on a sibling line "step" or "foster". */
  t: "p" | "c" | "s"; a?: string; b?: string; ps?: string[]; c?: string; ids?: string[]; k?: Rel;
  /** From a further parent beside the two main parents. */
  extra?: boolean;
  /** On a partner link: the couple divorced (dashed). */
  end?: boolean;
  /** With details (print): the wedding of the couple. */
  wed?: Fact;
}

/** Line pattern of a child not by birth: adopted dashed, foster dotted, step dash-dot (as the server picture). */
export const relDash = (k: Rel) => (k === "adopted" ? "6 4" : k === "foster" ? "0.5 4" : "8 3 1 3");
/** Width of the marker on a box for its label. */
export const relPillWidth = (label: string) => [...label].length * 5.4 + 12;
export interface Chart { title?: string; root?: string; view: View; generations: number; width: number; height: number; boxes: Box[]; links: Link[]; missing?: string }

/** slug → branch → open (true) or closed (false). */
export type Toggles = Record<string, Partial<Record<Branch, boolean>>>;

/** side: only the mother's or the father's side of the start person ("" = both). */
export type Side = "" | "mother" | "father";
export interface Spec { root: string; view: View; gens: number; title: string; toggles: Toggles; side?: Side }

const branchWords: Record<string, Branch> = {
  parents: "parents", parent: "parents", eltern: "parents", up: "parents", ancestors: "parents", vorfahren: "parents",
  siblings: "siblings", sibling: "siblings", geschwister: "siblings", sibs: "siblings",
  children: "children", child: "children", kinder: "children", down: "children", descendants: "children", nachkommen: "children",
};
const slugRe = /^@?([a-z0-9]+(?:-[a-z0-9]+)*)$/;

/** Reads "@x parents, @y" (no word: all three branches) into toggles. */
export function readToggles(v: string, open: boolean, into: Toggles) {
  for (const item of v.split(",")) {
    const [who, word, ...rest] = item.trim().split(/\s+/);
    const m = who ? slugRe.exec(who) : null;
    if (!m || rest.length) continue;
    const what = word ? branchWords[word.toLowerCase()] : undefined;
    if (word && !what) continue;
    const t = (into[m[1]] ??= {});
    for (const b of what ? [what] : (["parents", "siblings", "children"] as Branch[])) t[b] = open;
  }
}

export function readSide(v: string): Side | null {
  const s = v.trim().toLowerCase();
  if (/^(|both|beide|all|alle)$/.test(s)) return "";
  if (/^(mother|maternal|mother's side|mutter|mütterlich|mütterlicherseits|mutterseite)$/.test(s)) return "mother";
  if (/^(father|paternal|father's side|vater|väterlich|väterlicherseits|vaterseite)$/.test(s)) return "father";
  return null;
}

export function readView(v: string): View | null {
  const s = v.trim().toLowerCase();
  if (/^(family|familie|hourglass|sanduhr|all|alle)$/.test(s)) return "family";
  if (/^(ancestors|vorfahren|ahnen|up|pedigree|ahnentafel)$/.test(s)) return "ancestors";
  if (/^(descendants|nachkommen|down|nachfahren)$/.test(s)) return "descendants";
  if (/^(map|karte|herkunft|herkunftskarte|origins|origin map)$/.test(s)) return "map";
  return null;
}

/** The block's person, view, generations, title and branches (as the backend reads them). */
export function readSpec(src: string): Spec {
  const s: Spec = { root: "", view: "ancestors", gens: 4, title: "", toggles: {}, side: "" };
  for (const raw of src.split("\n")) {
    const l = raw.trim();
    const m = /^([a-zäöü]+)\s*:\s*(.*)$/i.exec(l);
    if (!m) {
      const r = slugRe.exec(l);
      if (r && !s.root) s.root = r[1];
      continue;
    }
    const key = m[1].toLowerCase(), v = m[2];
    if (["person", "root", "start", "startperson", "wurzel"].includes(key)) s.root = v.replace(/^@/, "").trim();
    else if (["view", "ansicht", "richtung", "direction"].includes(key)) s.view = readView(v) ?? s.view;
    else if (["generations", "generationen", "depth", "tiefe"].includes(key)) s.gens = Math.min(8, Math.max(1, Number(v) || 4));
    else if (["open", "offen", "auf"].includes(key)) readToggles(v, true, s.toggles);
    else if (["closed", "close", "zu", "geschlossen"].includes(key)) readToggles(v, false, s.toggles);
    else if (["title", "titel"].includes(key)) s.title = v.trim();
    else if (["side", "seite", "line", "linie"].includes(key)) s.side = readSide(v) ?? s.side;
  }
  return s;
}

/** Toggles as the chart tool's open and closed lists. */
export function toggleLists(t: Toggles) {
  const open: string[] = [], closed: string[] = [];
  for (const [slug, o] of Object.entries(t)) for (const [b, v] of Object.entries(o)) (v ? open : closed).push(`@${slug} ${b}`);
  return { open, closed };
}

/** The block text of a view, with its open and closed branches. */
export function specText(s: Spec): string {
  const { open, closed } = toggleLists(s.toggles);
  return [
    `@${s.root}`, `view: ${s.view}`, `generations: ${s.gens}`,
    ...(s.side ? [`side: ${s.side}`] : []),
    ...(open.length ? [`open: ${open.join(", ")}`] : []),
    ...(closed.length ? [`closed: ${closed.join(", ")}`] : []),
    ...(s.title ? [`title: ${s.title}`] : []),
  ].join("\n");
}

/** Which branch a handle opens or closes. */
export const handleBranch = (h: Handle): Branch | null => (h.act === "up" ? "parents" : h.act === "sibs" ? "siblings" : h.act === "down" ? "children" : null);

/**
 * The closed branches "Expand all" opens: siblings always, parents and
 * children only while they stay within the chosen generations – upwards
 * gens − 1 rows above the person (none in the descendants view), downwards
 * as many rows below. So three generations stay three generations.
 */
export function expandable(ch: Chart, gens: number): [string, Branch][] {
  const root = ch.boxes.find((b) => b.root);
  if (!root) return [];
  const top = ch.view === "descendants" ? 0 : -(gens - 1), bottom = gens - 1;
  const out: [string, Branch][] = [];
  for (const b of ch.boxes) {
    if (!b.slug) continue;
    const row = Math.round((b.y - root.y) / RH);
    for (const h of b.handles ?? []) {
      const br = handleBranch(h);
      if (h.open || !br) continue;
      if (br === "parents" && row - 1 < top) continue;
      if (br === "children" && row + 1 > bottom) continue;
      out.push([b.slug, br]);
    }
  }
  return out;
}

export function handleLabel(h: Handle): string {
  if (h.act === "tree") return "↑";
  if (h.open) return "−";
  return h.act === "up" ? "+" : `+${h.n ?? ""}`;
}

/** Where a handle sits relative to its box. */
export function handleRect(h: Handle, side?: string) {
  const w = Math.max(22, 8 + [...handleLabel(h)].length * 7);
  let x = W / 2 - w / 2, y = -9;
  if (h.act === "down") { y = H - 7; x += h.dx ?? 0; }
  if (h.act === "sibs") { y = H / 2 - 8; x = side === "right" ? W - 8 : -w + 8; }
  return { x, y, w };
}

/** The text lines of a box: name, life with birth name, place. */
export function boxLines(b: Box): string[] {
  const clip = (s: string, n: number) => ([...s].length > n ? `${[...s].slice(0, n - 1).join("")}…` : s);
  const second = [b.life, b.born].filter(Boolean).join(" · ");
  return [clip(b.name, 24), ...(second ? [clip(second, 28)] : []), ...(b.place ? [clip(b.place, 28)] : [])];
}

type Pt = { x: number; y: number };

/** The SVG path of a link (the same as LinkPath in the backend). */
/** The path of a link; a child link splits into the stem from the parents
 * and the drop to the child (styled for adopted, foster and step children). */
/** Box and row sizes a link path is drawn for (the print poster has larger boxes). */
export interface Dims { W: number; H: number; RH: number; PG: number }
const DIMS: Dims = { W, H, RH, PG };

export function linkPath(l: Link, pos: Map<string, Pt>, part: "all" | "stem" | "drop" = "all", dims: Dims = DIMS): string {
  const { W, H, RH, PG } = dims;
  if (l.t === "p") {
    const a = pos.get(l.a!), b = pos.get(l.b!);
    if (!a || !b) return "";
    const [L, R] = a.x < b.x ? [a, b] : [b, a];
    if (R.x - L.x - W > PG + 2) return `M${L.x + W - 18} ${L.y}V${L.y - 11}H${R.x + 18}V${R.y}`;
    return `M${L.x + W} ${L.y + H / 2}H${R.x}`;
  }
  if (l.t === "s") {
    const ps = (l.ids ?? []).map((i) => pos.get(i)).filter((p): p is Pt => !!p).sort((a, b) => a.x - b.x);
    if (ps.length < 2) return "";
    const y = ps[0].y - 14;
    return `M${ps[0].x + W / 2} ${ps[0].y}V${y}H${ps[ps.length - 1].x + W / 2}V${ps[0].y}` + ps.slice(1, -1).map((p) => `M${p.x + W / 2} ${y}V${p.y}`).join("");
  }
  const c = pos.get(l.c!);
  if (!c) return "";
  const ps = (l.ps ?? []).map((p) => pos.get(p)).filter((p): p is Pt => !!p);
  if (!ps.length) return "";
  const [L, R] = ps.length === 2 && ps[0].x > ps[1].x ? [ps[1], ps[0]] : [ps[0], ps[ps.length - 1]];
  let bus = c.y - (RH - H) / 2 + 4, cx = c.x + W / 2;
  let stem: string;
  if (ps.length === 2 && R.x - L.x - W <= PG + 2) {
    const sx = (L.x + W + R.x) / 2;
    stem = `M${sx} ${L.y + H / 2}V${bus}H${cx}`;
  } else if (ps.length === 2) {
    // Parents far apart: a fork from both of them, the children hang from it.
    const lx = L.x + W / 2, rx = R.x + W / 2;
    stem = `M${lx} ${L.y + H}V${bus}H${rx}V${R.y + H}`;
    if (cx < lx || cx > rx) stem += `M${cx < lx ? lx : rx} ${bus}H${cx}`;
  } else {
    const sx = L.x + W / 2;
    // A further parent (step, adoptive …): its own line, a little lower, landing beside the main one.
    if (l.extra) { bus += 10; cx += sx < cx ? -28 : 28; }
    stem = `M${sx} ${L.y + H}V${bus}H${cx}`;
  }
  if (part === "stem") return stem;
  if (part === "drop") return `M${cx} ${bus}V${c.y}`;
  return `${stem}M${cx} ${bus}V${c.y}`;
}

/** The nearest box in a direction for arrow keys (same row left/right; parents up; children down). */
export function neighbour(boxes: Box[], links: Link[], id: string, key: string): string | null {
  const me = boxes.find((b) => b.id === id);
  if (!me) return null;
  if (key === "ArrowUp" || key === "ArrowDown") {
    const up = key === "ArrowUp";
    const ids = links.flatMap((l) => (l.t !== "c" ? [] : up ? (l.c === id ? l.ps ?? [] : []) : (l.ps ?? []).includes(id) ? [l.c!] : []));
    const cand = boxes.filter((b) => ids.includes(b.id));
    if (!cand.length) return null;
    return cand.reduce((a, b) => (Math.abs(b.x - me.x) < Math.abs(a.x - me.x) ? b : a)).id;
  }
  const dir = key === "ArrowLeft" ? -1 : 1;
  let best: Box | null = null;
  for (const b of boxes) if (b.y === me.y && (b.x - me.x) * dir > 0 && (!best || Math.abs(b.x - me.x) < Math.abs(best.x - me.x))) best = b;
  return best?.id ?? null;
}

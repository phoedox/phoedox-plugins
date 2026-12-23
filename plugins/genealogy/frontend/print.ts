// The family tree as a print poster: the chart the reader has open, drawn
// again with larger boxes for the chosen details and fitted to a sheet of
// paper (A4 … A0). No DOM here, so it is testable; family-tree.ts shows the
// dialog and prints.

import { linkPath, relDash, PG, RH, W, type Box, type Chart, type Dims, type Fact, type Link } from "./tree-model";

export type Paper = "a4" | "a3" | "a2" | "a1" | "a0";
export type Orient = "auto" | "landscape" | "portrait";
export type DateMode = "none" | "years" | "full";
/** Which way the generations run on the poster: down the sheet (as on screen) or from left to right. */
export type Flow = "down" | "right";
/** One poster, or the father's and the mother's side of the person on a poster each. */
export type Split = "one" | "sides";

/** Paper sizes in millimetres, portrait (width, height). */
export const PAPERS: Record<Paper, [number, number]> = { a4: [210, 297], a3: [297, 420], a2: [420, 594], a1: [594, 841], a0: [841, 1189] };
/** Page margin in millimetres. */
export const MARGIN = 10;

export interface PrintOpts {
  paper: Paper; orient: Orient; dates: DateMode;
  places: boolean; born: boolean; occupation: boolean; wedding: boolean; colors: boolean;
  /** Heading on the sheet; empty = none. */
  title: string;
  flow: Flow; split: Split;
  /** The origin map instead of the tree (only paper, orientation and title apply). */
  map?: boolean;
  /** Background of the map: the built-in borders or tiles the reader agreed to. */
  bg?: "simple" | "osm" | "otm";
}

export const defaultOpts = (title: string): PrintOpts => ({
  paper: "a1", orient: "auto", dates: "full", places: true, born: true, occupation: false, wedding: true, colors: true, title, flow: "down", split: "one",
});

/** Genealogical signs: born, baptised, died, buried, married. */
const SIGN: Record<Fact["k"], string> = { birth: "*", baptism: "~", death: "†", burial: "□", wedding: "⚭", occupation: "" };

const NAME = 13, SMALL = 10.5, LINE = 13.5, PAD = 10, MAXW = 340;
const esc = (s: unknown) => String(s ?? "").replace(/[&<>"']/g, (m) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[m]!);
/** Rough text width for system sans-serif fonts. */
const textW = (s: string, size: number, bold = false) => [...s].length * size * (bold ? 0.58 : 0.53);

/** "* 12 March 1901, Lindenau" – the date and/or place of an event. */
export function factLine(f: Fact, places: boolean): string {
  if (f.k === "occupation") return f.text ?? "";
  const parts = [f.date, places ? f.place : ""].filter(Boolean);
  return parts.length ? `${SIGN[f.k]} ${parts.join(", ")}` : "";
}

/** The lines of a person on the poster; the first is the name. */
export function printLines(b: Box, o: PrintOpts): string[] {
  const out = [b.name];
  if (b.anonymous) return out;
  if (o.born && b.born) out.push(b.born);
  if (o.dates === "years") {
    const s = [b.life, o.places ? b.place : ""].filter(Boolean).join(" · ");
    if (s) out.push(s);
  } else if (o.dates === "full") {
    for (const f of b.facts ?? []) if (f.k !== "occupation") { const s = factLine(f, o.places); if (s) out.push(s); }
  } else if (o.places && b.place) out.push(b.place);
  if (o.occupation) for (const f of b.facts ?? []) if (f.k === "occupation" && f.text) out.push(f.text);
  return out;
}

/** The wedding text on a partner line, empty when not printed. */
export function weddingText(f: Fact | undefined, o: PrintOpts): string {
  if (!o.wedding || !f) return "";
  if (o.dates === "none") return o.places && f.place ? `${SIGN.wedding} ${f.place}` : "";
  const date = o.dates === "years" ? (/\d{3,4}/.exec(f.date ?? "")?.[0] ?? "") : f.date ?? "";
  const parts = [date, o.places ? f.place : ""].filter(Boolean);
  return parts.length ? `${SIGN.wedding} ${parts.join(", ")}` : "";
}

const cut = (s: string, size: number, max: number, bold = false) => {
  if (textW(s, size, bold) <= max) return s;
  let t = [...s];
  while (t.length > 1 && textW(t.join("") + "…", size, bold) > max) t = t.slice(0, -1);
  return t.join("") + "…";
};

export interface Poster { svg: string; w: number; h: number; people: number }

/** Draws the poster SVG (user units; the page scales it). */
export function posterSvg(ch: Chart, o: PrintOpts): Poster {
  const boxes = ch.boxes;
  const lines = new Map(boxes.map((b) => [b.id, printLines(b, o)]));
  const n = Math.max(1, ...[...lines.values()].map((l) => l.length));
  const widest = Math.max(0, ...[...lines.values()].flatMap((l) => l.map((s, i) => textW(s, i ? SMALL : NAME, !i))));
  const bw = Math.min(MAXW, Math.max(W, Math.ceil(widest + 2 * PAD + 6)));
  const bh = Math.max(56, PAD + NAME + (n - 1) * LINE + PAD);
  const weds = ch.links.some((l) => l.t === "p" && weddingText(l.wed, o));
  const rh = bh + 60 + (weds ? 8 : 0);
  const k = bw / W, dims: Dims = { W: bw, H: bh, RH: rh, PG: PG * k };
  const head = o.title ? 56 : 0, m = 24;
  const minX = Math.min(...boxes.map((b) => b.x)), minY = Math.min(...boxes.map((b) => b.y));
  const right = o.flow === "right";
  // Sideways: a generation is a column, and the places side by side on screen
  // become places one below the other (the boxes are wider than high, so more fit).
  const gapV = weds ? 26 : 14, slot = bh + gapV, colGap = 70;
  const pos = new Map(boxes.map((b) => {
    const row = Math.round((b.y - minY) / RH);
    return [b.id, right
      ? { x: row * (bw + colGap) + m, y: ((b.x - minX) / (W + PG)) * slot + m + head + 14 }
      : { x: (b.x - minX) * k + m, y: row * rh + m + head + 14 }];
  }));
  let w = 0, h = 0;
  for (const p of pos.values()) { w = Math.max(w, p.x + bw + m); h = Math.max(h, p.y + bh + m); }
  if (o.title) w = Math.max(w, textW(o.title, 26, true) + 2 * m);
  const path = (l: Link, part: "all" | "stem" | "drop") => (right ? sidePath(l, pos, part, { W: bw, H: bh, gap: gapV, col: colGap }) : linkPath(l, pos, part, dims));

  const out: string[] = [];
  out.push(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${r(w)} ${r(h)}" font-family="system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif">`);
  out.push(`<rect width="100%" height="100%" fill="#fff"/>`);
  if (o.title) out.push(`<text x="${r(w / 2)}" y="${m + 30}" text-anchor="middle" font-size="26" font-weight="700" fill="#111">${esc(o.title)}</text>`);
  out.push(`<g fill="none" stroke="#777" stroke-width="1.4">`);
  for (const l of ch.links) {
    const parts = l.t === "c" && l.k && !l.extra ? (["stem", "drop"] as const) : (["all"] as const);
    for (const part of parts) {
      const d = path(l, part);
      if (!d) continue;
      const dash = l.t === "p" ? (l.end ? "3 3" : "") : l.t === "s" ? (l.k ? relDash(l.k) : "1 3") : l.t === "c" && l.k && (part === "drop" || l.extra) ? relDash(l.k) : "";
      out.push(`<path d="${d}"${dash ? ` stroke-dasharray="${dash}"` : ""}/>`);
    }
  }
  out.push(`</g>`);
  // Weddings sit on the partner line, with a white halo where lines cross.
  for (const l of ch.links) {
    const s = l.t === "p" ? weddingText(l.wed, o) : "";
    const a = pos.get(l.a ?? ""), b = pos.get(l.b ?? "");
    if (!s || !a || !b) continue;
    if (right) {
      // Between the partners, one below the other.
      const [T, B] = a.y < b.y ? [a, b] : [b, a];
      const y = B.y - T.y - bh <= gapV + 3 ? (T.y + bh + B.y) / 2 + 4 : T.y + bh + gapV / 2 + 4;
      out.push(`<text x="${r(T.x + bw / 2)}" y="${r(y)}" text-anchor="middle" font-size="${SMALL}" fill="#333" stroke="#fff" stroke-width="4" paint-order="stroke">${esc(cut(s, SMALL, bw))}</text>`);
      continue;
    }
    const [L, R] = a.x < b.x ? [a, b] : [b, a];
    const near = R.x - L.x - bw <= dims.PG + 2;
    const x = near ? (L.x + bw + R.x) / 2 : (L.x + bw - 18 + R.x + 18) / 2;
    const y = near ? L.y + bh + 14 : L.y - 15;
    out.push(`<text x="${r(x)}" y="${r(y)}" text-anchor="middle" font-size="${SMALL}" fill="#333" stroke="#fff" stroke-width="4" paint-order="stroke">${esc(cut(s, SMALL, Math.max(bw, R.x - L.x)))}</text>`);
  }
  for (const b of boxes) {
    const p = pos.get(b.id)!, ls = lines.get(b.id)!;
    const bar = o.colors && (b.sex === "male" || b.sex === "female") ? (b.sex === "male" ? "#4a78d0" : "#d0508f") : "";
    out.push(`<g transform="translate(${r(p.x)},${r(p.y)})">`);
    out.push(`<rect width="${bw}" height="${bh}" rx="8" fill="#fff" stroke="${b.root ? "#333" : "#999"}" stroke-width="${b.root ? 2 : 1}"${b.anonymous ? ` stroke-dasharray="4 3"` : ""}/>`);
    if (bar) out.push(`<rect x="0" y="8" width="3.5" height="${bh - 16}" rx="1.5" fill="${bar}"/>`);
    ls.forEach((s, i) => {
      const y = PAD + NAME - 2 + i * LINE + (i ? 3 : 0);
      out.push(i ? `<text x="${PAD + 4}" y="${r(y)}" font-size="${SMALL}" fill="#444">${esc(cut(s, SMALL, bw - 2 * PAD - 4))}</text>`
        : `<text x="${PAD + 4}" y="${r(y)}" font-size="${NAME}" font-weight="600" fill="#111">${esc(cut(s, NAME, bw - 2 * PAD - 4, true))}</text>`);
    });
    out.push(`</g>`);
  }
  out.push(`</svg>`);
  return { svg: out.join(""), w, h, people: boxes.length };
}

const r = (v: number) => Math.round(v * 10) / 10;

type Pt = { x: number; y: number };

/**
 * A link when the generations run from left to right: linkPath turned by a
 * quarter – parents to the left of their children, partners and siblings
 * one below the other.
 */
export function sidePath(l: Link, pos: Map<string, Pt>, part: "all" | "stem" | "drop", d: { W: number; H: number; gap: number; col: number }): string {
  const { W, H, gap, col } = d;
  const near = (T: Pt, B: Pt) => B.y - T.y - H <= gap + 3;
  if (l.t === "p") {
    const a = pos.get(l.a!), b = pos.get(l.b!);
    if (!a || !b) return "";
    const [T, B] = a.y < b.y ? [a, b] : [b, a];
    if (near(T, B)) return `M${r(T.x + W / 2)} ${r(T.y + H)}V${r(B.y)}`;
    // Far apart: a bracket on the side away from the children, as above the boxes when the tree runs down.
    return `M${r(T.x)} ${r(T.y + H / 2)}H${r(T.x - 11)}V${r(B.y + H / 2)}H${r(B.x)}`;
  }
  if (l.t === "s") {
    const ps = (l.ids ?? []).map((i) => pos.get(i)).filter((p): p is Pt => !!p).sort((a, b) => a.y - b.y);
    if (ps.length < 2) return "";
    const x = ps[0].x - 14, f = ps[0], z = ps[ps.length - 1];
    return `M${r(f.x)} ${r(f.y + H / 2)}H${r(x)}V${r(z.y + H / 2)}H${r(z.x)}` + ps.slice(1, -1).map((p) => `M${r(x)} ${r(p.y + H / 2)}H${r(p.x)}`).join("");
  }
  const c = pos.get(l.c!);
  if (!c) return "";
  const ps = (l.ps ?? []).map((p) => pos.get(p)).filter((p): p is Pt => !!p);
  if (!ps.length) return "";
  const [T, B] = ps.length === 2 && ps[0].y > ps[1].y ? [ps[1], ps[0]] : [ps[0], ps[ps.length - 1]];
  let bus = c.x - col / 2 + 4, cy = c.y + H / 2;
  let stem: string;
  if (ps.length === 2 && near(T, B)) {
    stem = `M${r(T.x + W / 2)} ${r((T.y + H + B.y) / 2)}H${r(bus)}V${r(cy)}`;
  } else if (ps.length === 2) {
    // Parents far apart: a fork from both of them, the children hang from it.
    const ty = T.y + H / 2, by = B.y + H / 2;
    stem = `M${r(T.x + W)} ${r(ty)}H${r(bus)}V${r(by)}H${r(B.x + W)}`;
    if (cy < ty || cy > by) stem += `M${r(bus)} ${r(cy < ty ? ty : by)}V${r(cy)}`;
  } else {
    const sy = T.y + H / 2;
    // A further parent (step, adoptive …): its own line, a little further left, landing beside the main one.
    if (l.extra) { bus -= 10; cy += sy < cy ? -12 : 12; }
    stem = `M${r(T.x + W)} ${r(sy)}H${r(bus)}V${r(cy)}`;
  }
  if (part === "stem") return stem;
  if (part === "drop") return `M${r(bus)} ${r(cy)}H${r(c.x)}`;
  return `${stem}M${r(bus)} ${r(cy)}H${r(c.x)}`;
}

/** The person's two parents on the chart (the one on the left first), if both are shown. */
export function sideParents(ch: Chart): [Box, Box] | null {
  const root = ch.boxes.find((b) => b.root);
  const l = root && ch.links.find((l) => l.t === "c" && l.c === root.id && !l.extra && l.ps?.length === 2);
  const ps = l ? l.ps!.map((id) => ch.boxes.find((b) => b.id === id)) : [];
  if (ps.length !== 2 || !ps[0] || !ps[1]) return null;
  return ps[0].x < ps[1].x ? [ps[0], ps[1]] : [ps[1], ps[0]];
}

/**
 * The chart cut into the side of each parent: everything above the person
 * on that parent's side of the gap between the parents, plus the person and
 * the rows from the person down (siblings, partners, children) on both, so
 * each poster stands on its own. Null when the person has not two parents shown.
 */
export function splitSides(ch: Chart): [Chart, Chart] | null {
  const ps = sideParents(ch), root = ch.boxes.find((b) => b.root);
  if (!ps || !root) return null;
  const gap = (ps[0].x + W + ps[1].x) / 2;
  const side = (left: boolean): Chart => ({ ...ch, boxes: ch.boxes.filter((b) => b.y >= root.y || (b.x + W / 2 < gap) === left) });
  return [side(true), side(false)];
}

export interface Sheet {
  /** Page size in mm as printed (orientation applied). */
  wmm: number; hmm: number; landscape: boolean;
  /** Millimetres per poster unit. */
  scale: number;
  /** Size of the names on paper in points. */
  namePt: number;
}

/** Fits a poster onto the paper; "auto" takes the orientation with the larger print. */
export function fitSheet(w: number, h: number, o: Pick<PrintOpts, "paper" | "orient">): Sheet {
  const [pw, ph] = PAPERS[o.paper];
  const at = (landscape: boolean): Sheet => {
    const wmm = landscape ? ph : pw, hmm = landscape ? pw : ph;
    const scale = Math.min((wmm - 2 * MARGIN) / w, (hmm - 2 * MARGIN) / h);
    return { wmm, hmm, landscape, scale, namePt: (NAME * scale) / 0.3528 };
  };
  if (o.orient === "landscape") return at(true);
  if (o.orient === "portrait") return at(false);
  const l = at(true), p = at(false);
  return l.scale >= p.scale ? l : p;
}

/** Names smaller than this (pt) are hard to read on paper. */
export const MIN_PT = 6;

/** The smallest paper on which the names reach readPt, null if none does. */
export function paperFor(w: number, h: number, readPt = 8): Paper | null {
  for (const p of Object.keys(PAPERS) as Paper[]) if (fitSheet(w, h, { paper: p, orient: "auto" }).namePt >= readPt) return p;
  return null;
}

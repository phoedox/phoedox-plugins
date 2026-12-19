// The family tree as a print poster: the chart the reader has open, drawn
// again with larger boxes for the chosen details and fitted to a sheet of
// paper (A4 … A0). No DOM here, so it is testable; family-tree.ts shows the
// dialog and prints.

import { linkPath, relDash, PG, RH, W, type Box, type Chart, type Dims, type Fact } from "./tree-model";

export type Paper = "a4" | "a3" | "a2" | "a1" | "a0";
export type Orient = "auto" | "landscape" | "portrait";
export type DateMode = "none" | "years" | "full";

/** Paper sizes in millimetres, portrait (width, height). */
export const PAPERS: Record<Paper, [number, number]> = { a4: [210, 297], a3: [297, 420], a2: [420, 594], a1: [594, 841], a0: [841, 1189] };
/** Page margin in millimetres. */
export const MARGIN = 10;

export interface PrintOpts {
  paper: Paper; orient: Orient; dates: DateMode;
  places: boolean; born: boolean; occupation: boolean; wedding: boolean; colors: boolean;
  /** Heading on the sheet; empty = none. */
  title: string;
  /** The origin map instead of the tree (only paper, orientation and title apply). */
  map?: boolean;
  /** Background of the map: the built-in borders or tiles the reader agreed to. */
  bg?: "simple" | "osm" | "otm";
}

export const defaultOpts = (title: string): PrintOpts => ({
  paper: "a1", orient: "auto", dates: "full", places: true, born: true, occupation: false, wedding: true, colors: true, title,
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
  const pos = new Map(boxes.map((b) => [b.id, { x: (b.x - minX) * k + m, y: Math.round((b.y - minY) / RH) * rh + m + head + 14 }]));
  let w = 0, h = 0;
  for (const p of pos.values()) { w = Math.max(w, p.x + bw + m); h = Math.max(h, p.y + bh + m); }
  if (o.title) w = Math.max(w, textW(o.title, 26, true) + 2 * m);

  const out: string[] = [];
  out.push(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${r(w)} ${r(h)}" font-family="system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif">`);
  out.push(`<rect width="100%" height="100%" fill="#fff"/>`);
  if (o.title) out.push(`<text x="${r(w / 2)}" y="${m + 30}" text-anchor="middle" font-size="26" font-weight="700" fill="#111">${esc(o.title)}</text>`);
  out.push(`<g fill="none" stroke="#777" stroke-width="1.4">`);
  for (const l of ch.links) {
    const parts = l.t === "c" && l.k && !l.extra ? (["stem", "drop"] as const) : (["all"] as const);
    for (const part of parts) {
      const d = linkPath(l, pos, part, dims);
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

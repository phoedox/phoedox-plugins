// The origin map without the DOM: country borders around the places, the
// ancestors' places as dots, a line from the parents' places to the child's
// in the colour of the family line, labels that do not overlap and a legend.
// The same SVG serves the screen (colours from tokens) and paper (fixed
// colours). Borders: Natural Earth 1:50m (public domain), today's borders.

import { ARCS, COUNTRIES } from "./basemap-data";

export interface MapPerson { id: string; name: string; life?: string; sex?: string; gen: number; line: number; place?: string; kind?: string }
export interface MapPlace { slug: string; name: string; label?: string; lat?: number; lon?: number; n: number }
export interface MapData {
  root: string; name: string; generations: number;
  people: MapPerson[]; links: { from: string; to: string }[];
  lines: { label: string; person: string }[];
  places: MapPlace[]; missing: MapPlace[]; noPlace: number;
}

/** Line colours: tokens on screen, the light theme's values on paper. */
const TOKENS = ["blue", "orange", "green", "purple", "red", "yellow", "pink", "gray"];
const PAPER = ["#2f5bc0", "#b84a0c", "#2c8a4b", "#7a3eb8", "#b4372f", "#8a6a00", "#b0306f", "#6b6159"];
export const lineColor = (i: number, paper = false) => (i < 0 ? (paper ? "#333" : "var(--fg)") : paper ? PAPER[i % 8] : `var(--tc-${TOKENS[i % 8]})`);

type LL = [number, number];
let decoded: LL[][] | null = null;
/** The border arcs in degrees (lon, lat), decoded once. */
function arcs(): LL[][] {
  if (decoded) return decoded;
  decoded = ARCS.split(";").map((a) => {
    const v = a ? a.split(",").map(Number) : [];
    const out: LL[] = [];
    let x = 0, y = 0;
    for (let i = 0; i + 1 < v.length; i += 2) { x += v[i]; y += v[i + 1]; out.push([x / 100, y / 100]); }
    return out;
  });
  return decoded;
}

function ring(idx: number[]): LL[] {
  const A = arcs(), out: LL[] = [];
  for (const i of idx) {
    const a = i >= 0 ? A[i] : [...A[~i]].reverse();
    out.push(...(out.length ? a.slice(1) : a));
  }
  return out;
}

export interface View { lon0: number; lat0: number; lon1: number; lat1: number }

/**
 * The area to show: all places with a margin, at least 1.5° high. With an
 * aspect (width / height on the ground) the area has exactly that shape,
 * otherwise it stays between 0.7 and 1.6.
 */
export function viewOf(places: { lat?: number; lon?: number }[], aspect?: number): View {
  const ps = places.filter((p) => p.lat != null && p.lon != null);
  if (!ps.length) return { lon0: 5, lat0: 47, lon1: 16, lat1: 55 };
  let lon0 = Math.min(...ps.map((p) => p.lon!)), lon1 = Math.max(...ps.map((p) => p.lon!));
  let lat0 = Math.min(...ps.map((p) => p.lat!)), lat1 = Math.max(...ps.map((p) => p.lat!));
  const k = Math.cos((((lat0 + lat1) / 2) * Math.PI) / 180);
  // At least 1.5° high and wide on the ground.
  const grow = (a: number, b: number, span: number): [number, number] => { const c = (a + b) / 2, s = Math.max(b - a, span); return [c - s / 2, c + s / 2]; };
  [lat0, lat1] = grow(lat0, lat1, 1.5);
  [lon0, lon1] = grow(lon0, lon1, 1.5 / k);
  // The margin first, so that the shape below is exact.
  const pl = (lon1 - lon0) * 0.12, pt = (lat1 - lat0) * 0.12;
  lon0 -= pl; lon1 += pl; lat0 -= pt; lat1 += pt;
  const w = (lon1 - lon0) * k, h = lat1 - lat0;
  const lo = aspect ?? 0.7, hi = aspect ?? 1.6;
  if (w / h > hi) [lat0, lat1] = grow(lat0, lat1, w / hi);
  if (w / h < lo) [lon0, lon1] = grow(lon0, lon1, (h * lo) / k);
  return { lon0, lon1, lat0: Math.max(-85, lat0), lat1: Math.min(85, lat1) };
}

export interface MapOpts {
  /** Width in user units; the height follows the area. */
  width?: number;
  /** Width / height of the map area (the screen element); free on paper. */
  aspect?: number;
  paper?: boolean;
  title?: string;
  labels?: boolean;
  /** Texts: the person's own line in the legend, "line of …". */
  texts: { you: string; line: (label: string) => string };
}

export interface PlacedPlace { slug: string; x: number; y: number; r: number; color: string }
export interface MapPicture { svg: string; w: number; h: number; places: PlacedPlace[] }

const esc = (s: unknown) => String(s ?? "").replace(/[&<>"']/g, (m) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[m]!);
const r1 = (v: number) => Math.round(v * 10) / 10;
const textW = (s: string, size: number) => [...s].length * size * 0.56;

/** Draws the origin map. */
export function mapSvg(d: MapData, o: MapOpts): MapPicture {
  const v = viewOf(d.places, o.aspect);
  const k = Math.cos((((v.lat0 + v.lat1) / 2) * Math.PI) / 180);
  const head = o.title ? 60 : 0;
  const W = o.width ?? 1200, S = W / ((v.lon1 - v.lon0) * k), H = (v.lat1 - v.lat0) * S;
  const X = (lon: number) => (lon - v.lon0) * k * S, Y = (lat: number) => (v.lat1 - lat) * S + head;
  const paper = !!o.paper;
  const out: string[] = [];
  out.push(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${r1(W)} ${r1(H + head)}" font-family="system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif">`);
  out.push(`<style>${paper
    ? ".sea{fill:#eef2f5}.c{fill:#f7f3ee;stroke:#b5aca2;stroke-width:.8}.lb{fill:#222;stroke:#fff}.lg{fill:#fff;stroke:#bbb}.lt{fill:#222}.ttl{fill:#111}.dot{stroke:#fff}"
    : ".sea{fill:var(--bg)}.c{fill:var(--surface);stroke:var(--line);stroke-width:.8}.lb{fill:var(--fg);stroke:var(--bg)}.lg{fill:var(--surface);stroke:var(--line)}.lt{fill:var(--fg)}.ttl{fill:var(--fg)}.dot{stroke:var(--surface)}"}
.l{fill:none;stroke-linecap:round}.lb{paint-order:stroke;stroke-width:3.5;stroke-linejoin:round;font-size:12px}.dot{stroke-width:1.5}.root{fill:none;stroke-width:2.5}</style>`);
  out.push(`<rect class="sea" width="100%" height="100%"/>`);
  if (o.title) out.push(`<text class="ttl" x="${r1(W / 2)}" y="40" text-anchor="middle" font-size="26" font-weight="700">${esc(o.title)}</text>`);
  // Countries that touch the area; clipped to the map.
  out.push(`<clipPath id="mclip"><rect y="${head}" width="${r1(W)}" height="${r1(H)}"/></clipPath><g clip-path="url(#mclip)">`);
  const m = 2;
  for (const [, polys] of COUNTRIES) {
    let d = "", hit = false;
    for (const poly of polys) for (const idx of poly) {
      const pts = ring(idx);
      if (!pts.length) continue;
      if (!hit) for (const [lon, lat] of pts) if (lon > v.lon0 - m && lon < v.lon1 + m && lat > v.lat0 - m && lat < v.lat1 + m) { hit = true; break; }
      d += "M" + pts.map(([lon, lat]) => `${r1(X(lon))} ${r1(Y(lat))}`).join("L") + "Z";
    }
    if (hit) out.push(`<path class="c" d="${d}"/>`);
  }
  out.push(`</g>`);

  const byId = new Map(d.people.map((p) => [p.id, p]));
  const at = new Map(d.places.filter((p) => p.lat != null && p.lon != null).map((p) => [p.slug, p]));
  const pos = (p?: MapPerson) => { const pl = p?.place ? at.get(p.place) : undefined; return pl ? { x: X(pl.lon!), y: Y(pl.lat!) } : null; };
  // Lines: from the parent's place to the child's, older generations first (below).
  const links = d.links.map((l) => ({ a: byId.get(l.from), b: byId.get(l.to) })).filter((l) => l.a && l.b).sort((x, y) => y.a!.gen - x.a!.gen);
  const used = new Set<number>();
  const segs: string[] = [];
  for (const { a, b } of links) {
    const p = pos(a), q = pos(b);
    if (!p || !q) continue;
    const dx = q.x - p.x, dy = q.y - p.y, len = Math.hypot(dx, dy);
    if (len < 3) continue;
    used.add(a!.line);
    const c = { x: (p.x + q.x) / 2 - dy * 0.18, y: (p.y + q.y) / 2 + dx * 0.18 };
    const w = Math.max(1.4, 3.4 - a!.gen * 0.28);
    segs.push(`<path class="l" d="M${r1(p.x)} ${r1(p.y)}Q${r1(c.x)} ${r1(c.y)} ${r1(q.x)} ${r1(q.y)}" stroke="${lineColor(a!.line, paper)}" stroke-width="${r1(w)}" stroke-opacity="${paper ? 0.85 : 0.8}" marker-end="url(#ar${a!.line < 0 ? "x" : a!.line % 8})"/>`);
  }
  out.push(`<defs>${[-1, 0, 1, 2, 3, 4, 5, 6, 7].map((i) => `<marker id="ar${i < 0 ? "x" : i}" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse"><path d="M0 1L10 5L0 9z" fill="${lineColor(i, paper)}"/></marker>`).join("")}</defs>`);
  out.push(...segs);

  // Places: the size grows with the people, the colour is the line most of them belong to.
  const placed: PlacedPlace[] = [];
  const people = new Map<string, MapPerson[]>();
  for (const p of d.people) if (p.place && at.has(p.place)) people.set(p.place, [...(people.get(p.place) ?? []), p]);
  const rootPlace = byId.get(d.root)?.place;
  const order = [...people.keys()].sort((x, y) => people.get(y)!.length - people.get(x)!.length);
  for (const slug of order) {
    const pl = at.get(slug)!, ps = people.get(slug)!;
    const count = new Map<number, number>();
    for (const p of ps) count.set(p.line, (count.get(p.line) ?? 0) + 1);
    const line = [...count].sort((x, y) => y[1] - x[1])[0][0];
    placed.push({ slug, x: X(pl.lon!), y: Y(pl.lat!), r: 4.5 + Math.sqrt(ps.length) * 2, color: lineColor(line, paper) });
  }
  for (const p of [...placed].reverse()) {
    out.push(`<circle class="dot" data-place="${esc(p.slug)}" cx="${r1(p.x)}" cy="${r1(p.y)}" r="${r1(p.r)}" fill="${p.color}"/>`);
    if (p.slug === rootPlace) out.push(`<circle class="root" cx="${r1(p.x)}" cy="${r1(p.y)}" r="${r1(p.r + 4)}" stroke="${lineColor(-1, paper)}"/>`);
  }
  // Labels: right, left, above or below the dot, wherever they do not overlap.
  if (o.labels !== false) {
    const boxes: [number, number, number, number][] = placed.map((p) => [p.x - p.r, p.y - p.r, p.x + p.r, p.y + p.r]);
    const free = (b: [number, number, number, number]) => b[0] >= 0 && b[2] <= W && b[1] >= head && b[3] <= H + head && !boxes.some((o2) => b[0] < o2[2] && b[2] > o2[0] && b[1] < o2[3] && b[3] > o2[1]);
    for (const p of placed) {
      const name = at.get(p.slug)!.name, w = textW(name, 12), h = 14;
      const tries: [number, number, string][] = [[p.x + p.r + 4, p.y + 4, "start"], [p.x - p.r - 4, p.y + 4, "end"], [p.x, p.y - p.r - 5, "middle"], [p.x, p.y + p.r + 13, "middle"]];
      for (const [tx, ty, anchor] of tries) {
        const x0 = anchor === "start" ? tx : anchor === "end" ? tx - w : tx - w / 2;
        const b: [number, number, number, number] = [x0, ty - h + 3, x0 + w, ty + 3];
        if (!free(b)) continue;
        boxes.push(b);
        out.push(`<text class="lb" x="${r1(tx)}" y="${r1(ty)}" text-anchor="${anchor}">${esc(name)}</text>`);
        break;
      }
    }
  }
  // Legend: the person, then the family lines.
  const rows: [string, string][] = [[lineColor(-1, paper), o.texts.you]];
  d.lines.forEach((l, i) => rows.push([lineColor(i, paper), o.texts.line(l.label || "?")]));
  const lw = Math.max(...rows.map(([, s]) => textW(s, 12))) + 44, lh = rows.length * 20 + 14;
  out.push(`<g transform="translate(12,${r1(head + H - lh - 12)})"><rect class="lg" width="${r1(lw)}" height="${lh}" rx="8"/>`);
  rows.forEach(([c, s], i) => out.push(`<line x1="12" x2="30" y1="${17 + i * 20}" y2="${17 + i * 20}" stroke="${c}" stroke-width="3" stroke-linecap="round"/><text class="lt" x="38" y="${21 + i * 20}" font-size="12">${esc(s)}</text>`));
  out.push(`</g></svg>`);
  return { svg: out.join(""), w: W, h: H + head, places: placed };
}

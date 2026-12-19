// The origin map without the DOM: country borders around the places, the
// ancestors' places as dots, a line from the parents' places to the child's
// in the colour of the family line, labels that do not overlap and a legend.
// The same SVG serves the screen (colours from tokens) and paper (fixed
// colours). Background: Natural Earth 1:50m borders of today (public domain)
// built in, or tiles of OpenStreetMap / OpenTopoMap after the reader agreed.
// Web Mercator, so places sit on the tiles.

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

/** Web Mercator in [0, 1] (the projection of the map tiles). */
export const mx = (lon: number) => (lon + 180) / 360;
export const my = (lat: number) => {
  const t = Math.sin((Math.max(-85, Math.min(85, lat)) * Math.PI) / 180);
  return 0.5 - Math.log((1 + t) / (1 - t)) / (4 * Math.PI);
};

/** The area of the map in Web Mercator units (x to the east, y to the south). */
export interface View { x0: number; y0: number; x1: number; y1: number }

/**
 * The area to show: all places with a margin, at least 1.5° high. With an
 * aspect (width / height) the area has exactly that shape, otherwise it
 * stays between 0.7 and 1.6. Mercator keeps shapes true, so the same area
 * fits under the map tiles.
 */
export function viewOf(places: { lat?: number; lon?: number }[], aspect?: number): View {
  const ps = places.filter((p) => p.lat != null && p.lon != null);
  const pts = ps.length ? ps.map((p) => [mx(p.lon!), my(p.lat!)]) : [[mx(5), my(55)], [mx(16), my(47)]];
  let x0 = Math.min(...pts.map((p) => p[0])), x1 = Math.max(...pts.map((p) => p[0]));
  let y0 = Math.min(...pts.map((p) => p[1])), y1 = Math.max(...pts.map((p) => p[1]));
  // At least 1.5° of latitude, in both directions (Mercator is true to shape).
  const lat = ps.length ? ps.reduce((a, p) => a + p.lat!, 0) / ps.length : 51;
  const min = my(lat - 0.75) - my(lat + 0.75);
  const grow = (a: number, b: number, span: number): [number, number] => { const c = (a + b) / 2, s = Math.max(b - a, span); return [c - s / 2, c + s / 2]; };
  [x0, x1] = grow(x0, x1, min);
  [y0, y1] = grow(y0, y1, min);
  // The margin first, so that the shape below is exact.
  const px = (x1 - x0) * 0.12, py = (y1 - y0) * 0.12;
  x0 -= px; x1 += px; y0 -= py; y1 += py;
  const lo = aspect ?? 0.7, hi = aspect ?? 1.6;
  const w = x1 - x0, h = y1 - y0;
  if (w / h > hi) [y0, y1] = grow(y0, y1, w / hi);
  if (w / h < lo) [x0, x1] = grow(x0, x1, h * lo);
  return { x0, x1, y0, y1 };
}

/** Map backgrounds: the built-in borders, or tiles of OpenStreetMap or OpenTopoMap. */
export type Bg = "simple" | "osm" | "otm";
export const TILES: Record<Exclude<Bg, "simple">, { url: (z: number, x: number, y: number) => string; max: number; attr: string; host: string }> = {
  osm: { url: (z, x, y) => `https://tile.openstreetmap.org/${z}/${x}/${y}.png`, max: 19, host: "tile.openstreetmap.org", attr: "© OpenStreetMap contributors" },
  otm: { url: (z, x, y) => `https://${"abc"[(x + y) % 3]}.tile.opentopomap.org/${z}/${x}/${y}.png`, max: 17, host: "opentopomap.org",
    attr: "© OpenStreetMap contributors, SRTM · map style © OpenTopoMap (CC-BY-SA)" },
};
export const attribution = (bg: Bg) => (bg === "simple" ? "Natural Earth" : TILES[bg].attr);

export interface Tile { href: string; x: number; y: number; s: number }

/**
 * The tiles that cover part of the map (area in user units of the picture)
 * at a zoom that gives about pxWidth pixels across the area, with at most
 * max tiles (the tile servers forbid bulk downloads).
 */
export function tilesFor(p: Pick<MapPicture, "view" | "w" | "head">, bg: Bg, area: { x: number; y: number; w: number; h: number }, pxWidth: number, max = 80): { z: number; tiles: Tile[] } {
  if (bg === "simple") return { z: 0, tiles: [] };
  const t = TILES[bg], v = p.view, S = p.w / (v.x1 - v.x0);
  // Mercator units of the area.
  const ax0 = Math.max(0, v.x0 + area.x / S), ax1 = Math.min(1, v.x0 + (area.x + area.w) / S);
  const ay0 = Math.max(0, v.y0 + (area.y - p.head) / S), ay1 = Math.min(1, v.y0 + (area.y - p.head + area.h) / S);
  if (ax1 <= ax0 || ay1 <= ay0) return { z: 0, tiles: [] };
  let z = Math.max(1, Math.min(t.max, Math.round(Math.log2(pxWidth / ((ax1 - ax0) * 256)))));
  const count = (z: number) => (Math.floor(ax1 * 2 ** z) - Math.floor(ax0 * 2 ** z) + 1) * (Math.floor(ay1 * 2 ** z) - Math.floor(ay0 * 2 ** z) + 1);
  while (z > 1 && count(z) > max) z--;
  const n = 2 ** z, s = S / n, tiles: Tile[] = [];
  for (let ty = Math.floor(ay0 * n); ty <= Math.min(n - 1, Math.floor(ay1 * n)); ty++)
    for (let tx = Math.floor(ax0 * n); tx <= Math.min(n - 1, Math.floor(ax1 * n)); tx++)
      tiles.push({ href: t.url(z, tx, ty), x: (tx / n - v.x0) * S, y: (ty / n - v.y0) * S + p.head, s });
  return { z, tiles };
}

/** SVG images of tiles (a hair larger, so no seams show). */
export const tileImages = (ts: Tile[]) =>
  ts.map((t) => `<image href="${esc(t.href)}" x="${r2(t.x)}" y="${r2(t.y)}" width="${r2(t.s + 0.6)}" height="${r2(t.s + 0.6)}" preserveAspectRatio="none"/>`).join("");

export interface MapOpts {
  /** Width in user units; the height follows the area. */
  width?: number;
  /** Width / height of the map area (the screen element); free on paper. */
  aspect?: number;
  /** The background; with tiles the countries are left out (the tiles have them). */
  bg?: Bg;
  /** On paper: the tiles drawn in, about this many pixels across (else an empty layer to fill). */
  tilePx?: number;
  paper?: boolean;
  title?: string;
  labels?: boolean;
  /** Texts: the person's own line in the legend, "line of …". */
  texts: { you: string; line: (label: string) => string };
}

export interface PlacedPlace { slug: string; x: number; y: number; r: number; color: string }
export interface MapPicture { svg: string; w: number; h: number; head: number; view: View; places: PlacedPlace[] }

const esc = (s: unknown) => String(s ?? "").replace(/[&<>"']/g, (m) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[m]!);
const r1 = (v: number) => Math.round(v * 10) / 10;
// Enough digits for deep zoom, where a screen pixel is a fraction of a map unit.
const r2 = (v: number) => Math.round(v * 1000) / 1000;
const textW = (s: string, size: number) => [...s].length * size * 0.56;

/** Draws the origin map. */
export function mapSvg(d: MapData, o: MapOpts): MapPicture {
  const v = viewOf(d.places, o.aspect);
  const head = o.title ? 60 : 0, bg = o.bg ?? "simple";
  const W = o.width ?? 1200, S = W / (v.x1 - v.x0), H = (v.y1 - v.y0) * S;
  const X = (lon: number) => (mx(lon) - v.x0) * S, Y = (lat: number) => (my(lat) - v.y0) * S + head;
  const paper = !!o.paper;
  const out: string[] = [];
  out.push(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${r1(W)} ${r1(H + head)}" font-family="system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif">`);
  out.push(`<style>${paper
    ? ".sea{fill:#eef2f5}.c{fill:#f7f3ee;stroke:#b5aca2;stroke-width:.8}.lb{fill:#222;stroke:#fff}.lg{fill:#fff;stroke:#bbb}.lt{fill:#222}.ttl{fill:#111}.dot{stroke:#fff}"
    : ".sea{fill:var(--bg)}.c{fill:var(--surface);stroke:var(--line);stroke-width:.8}.lb{fill:var(--fg);stroke:var(--bg)}.lg{fill:var(--surface);stroke:var(--line)}.lt{fill:var(--fg)}.ttl{fill:var(--fg)}.dot{stroke:var(--surface)}"}
.tiles image{image-rendering:auto}.l{fill:none;stroke-linecap:round}.lb{paint-order:stroke;stroke-linejoin:round}.root{fill:none}</style>`);
  out.push(`<rect class="sea" width="100%" height="100%"/>`);
  if (o.title) out.push(`<text class="ttl" x="${r1(W / 2)}" y="40" text-anchor="middle" font-size="26" font-weight="700">${esc(o.title)}</text>`);
  // The background, clipped to the map: tiles, or the countries that touch the area.
  out.push(`<clipPath id="mclip"><rect y="${head}" width="${r1(W)}" height="${r1(H)}"/></clipPath><g clip-path="url(#mclip)">`);
  if (bg !== "simple") {
    const pic = { view: v, w: W, head };
    out.push(`<g class="tiles">${o.tilePx ? tileImages(tilesFor(pic, bg, { x: 0, y: head, w: W, h: H }, o.tilePx, 100).tiles) : ""}</g>`);
  } else {
    const m = 0.01;
    for (const [, polys] of COUNTRIES) {
      let d = "", hit = false;
      for (const poly of polys) for (const idx of poly) {
        const pts = ring(idx);
        if (!pts.length) continue;
        if (!hit) for (const [lon, lat] of pts) { const x = mx(lon), y = my(lat); if (x > v.x0 - m && x < v.x1 + m && y > v.y0 - m && y < v.y1 + m) { hit = true; break; } }
        d += "M" + pts.map(([lon, lat]) => `${r1(X(lon))} ${r1(Y(lat))}`).join("L") + "Z";
      }
      if (hit) out.push(`<path class="c" d="${d}"/>`);
    }
  }
  out.push(`</g>`);

  const ov = mapOverlay(d, { view: v, w: W, head }, { x: 0, y: head, w: W, h: H }, 1, o.texts, paper, o.labels !== false);
  out.push(`<g class="ov">${ov.svg}</g>`);
  // On paper the sources of the background go on the sheet.
  if (paper) out.push(`<text x="${r1(W - 8)}" y="${r1(head + H - 8)}" text-anchor="end" font-size="9" fill="#555" stroke="#fff" stroke-width="3" paint-order="stroke">${esc(attribution(bg))}</text>`);
  out.push(`</svg>`);
  return { svg: out.join(""), w: W, h: H + head, head, view: v, places: ov.places };
}

/**
 * Lines, places, names and legend of the map for the part `area` (map units)
 * at `u` map units per screen pixel: on screen they are drawn again at every
 * zoom, so they keep their size while the background grows, and names hidden
 * by others appear when there is room.
 */
export function mapOverlay(d: MapData, pic: Pick<MapPicture, "view" | "w" | "head">, area: { x: number; y: number; w: number; h: number }, u: number, texts: MapOpts["texts"], paper = false, labels = true): { svg: string; places: PlacedPlace[] } {
  const v = pic.view, S = pic.w / (v.x1 - v.x0), head = pic.head;
  const X = (lon: number) => (mx(lon) - v.x0) * S, Y = (lat: number) => (my(lat) - v.y0) * S + head;
  const out: string[] = [];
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
    if (len < 3 * u) continue;
    used.add(a!.line);
    const c = { x: (p.x + q.x) / 2 - dy * 0.18, y: (p.y + q.y) / 2 + dx * 0.18 };
    const w = Math.max(1.4, 3.4 - a!.gen * 0.28) * u;
    segs.push(`<path class="l" d="M${r2(p.x)} ${r2(p.y)}Q${r2(c.x)} ${r2(c.y)} ${r2(q.x)} ${r2(q.y)}" stroke="${lineColor(a!.line, paper)}" stroke-width="${r2(w)}" stroke-opacity="${paper ? 0.85 : 0.8}" marker-end="url(#ar${a!.line < 0 ? "x" : a!.line % 8})"/>`);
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
    placed.push({ slug, x: X(pl.lon!), y: Y(pl.lat!), r: (4.5 + Math.sqrt(ps.length) * 2) * u, color: lineColor(line, paper) });
  }
  for (const p of [...placed].reverse()) {
    out.push(`<circle class="dot" data-place="${esc(p.slug)}" cx="${r2(p.x)}" cy="${r2(p.y)}" r="${r2(p.r)}" fill="${p.color}" stroke-width="${r2(1.5 * u)}"/>`);
    if (p.slug === rootPlace) out.push(`<circle class="root" cx="${r2(p.x)}" cy="${r2(p.y)}" r="${r2(p.r + 4 * u)}" stroke="${lineColor(-1, paper)}" stroke-width="${r2(2.5 * u)}"/>`);
  }
  // Labels: right, left, above or below the dot, wherever they do not overlap.
  if (labels) {
    const boxes: [number, number, number, number][] = placed.map((p) => [p.x - p.r, p.y - p.r, p.x + p.r, p.y + p.r]);
    const free = (b: [number, number, number, number]) => b[0] >= area.x && b[2] <= area.x + area.w && b[1] >= area.y && b[3] <= area.y + area.h && !boxes.some((o2) => b[0] < o2[2] && b[2] > o2[0] && b[1] < o2[3] && b[3] > o2[1]);
    for (const p of placed) {
      const name = at.get(p.slug)!.name, w = textW(name, 12) * u, h = 14 * u;
      const tries: [number, number, string][] = [[p.x + p.r + 4 * u, p.y + 4 * u, "start"], [p.x - p.r - 4 * u, p.y + 4 * u, "end"], [p.x, p.y - p.r - 5 * u, "middle"], [p.x, p.y + p.r + 13 * u, "middle"]];
      for (const [tx, ty, anchor] of tries) {
        const x0 = anchor === "start" ? tx : anchor === "end" ? tx - w : tx - w / 2;
        const b: [number, number, number, number] = [x0, ty - h + 3 * u, x0 + w, ty + 3 * u];
        if (!free(b)) continue;
        boxes.push(b);
        out.push(`<text class="lb" x="${r2(tx)}" y="${r2(ty)}" text-anchor="${anchor}" font-size="${r2(12 * u)}" stroke-width="${r2(3.5 * u)}">${esc(name)}</text>`);
        break;
      }
    }
  }
  // Legend: the person, then the family lines.
  const rows: [string, string][] = [[lineColor(-1, paper), texts.you]];
  d.lines.forEach((l, i) => rows.push([lineColor(i, paper), texts.line(l.label || "?")]));
  const lw = Math.max(...rows.map(([, s]) => textW(s, 12))) + 44, lh = rows.length * 20 + 14;
  out.push(`<g transform="translate(${r2(area.x + 12 * u)},${r2(area.y + area.h - (lh + 12) * u)}) scale(${r2(u)})"><rect class="lg" width="${r1(lw)}" height="${lh}" rx="8"/>`);
  rows.forEach(([c, s], i) => out.push(`<line x1="12" x2="30" y1="${17 + i * 20}" y2="${17 + i * 20}" stroke="${c}" stroke-width="3" stroke-linecap="round"/><text class="lt" x="38" y="${21 + i * 20}" font-size="12">${esc(s)}</text>`));
  out.push(`</g>`);
  return { svg: out.join(""), places: placed };
}

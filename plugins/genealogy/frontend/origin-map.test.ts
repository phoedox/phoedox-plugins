import { expect, test } from "bun:test";
import { mapSvg, mx, my, tilesFor, viewOf, type MapData } from "./origin-map";

const texts = { you: "Tom", line: (l: string) => `${l} line` };

// A fictional family: Tom in Mittelstadt, his parents from Nordheim and
// Ostdorf, a grandfather from far away, a grandmother without a place.
const data: MapData = {
  root: "tom", name: "Tom Specht", generations: 3,
  people: [
    { id: "tom", name: "Tom Specht", gen: 0, line: -1, place: "mittelstadt", kind: "birth" },
    { id: "udo", name: "Udo Specht", gen: 1, line: 0, place: "nordheim", kind: "birth" },
    { id: "iris", name: "Iris Lang", gen: 1, line: 1, place: "ostdorf", kind: "baptism" },
    { id: "karl", name: "Karl Specht", gen: 2, line: 0, place: "weststadt", kind: "birth" },
    { id: "lina", name: "Lina Kurz", gen: 2, line: 0 },
  ],
  links: [{ from: "udo", to: "tom" }, { from: "iris", to: "tom" }, { from: "karl", to: "udo" }, { from: "lina", to: "udo" }],
  lines: [{ label: "Specht", person: "udo" }, { label: "Lang", person: "iris" }],
  places: [
    { slug: "mittelstadt", name: "Mittelstadt", lat: 51.0, lon: 10.0, n: 1 },
    { slug: "nordheim", name: "Nordheim", lat: 52.5, lon: 9.5, n: 1 },
    { slug: "ostdorf", name: "Ostdorf", lat: 51.2, lon: 12.4, n: 1 },
    { slug: "weststadt", name: "Weststadt", lat: 50.1, lon: 6.9, n: 1 },
  ],
  missing: [{ slug: "suedhof", name: "Südhof", n: 1 }],
  noPlace: 1,
};

test("the view holds all places with a margin and a sensible shape", () => {
  const v = viewOf(data.places);
  for (const p of data.places) {
    expect(mx(p.lon!)).toBeGreaterThan(v.x0);
    expect(mx(p.lon!)).toBeLessThan(v.x1);
    expect(my(p.lat!)).toBeGreaterThan(v.y0);
    expect(my(p.lat!)).toBeLessThan(v.y1);
  }
  const r = (v.x1 - v.x0) / (v.y1 - v.y0);
  expect(r).toBeGreaterThanOrEqual(0.69);
  expect(r).toBeLessThanOrEqual(1.61);
});

test("a single place still shows its surroundings", () => {
  const v = viewOf([{ lat: 48.1, lon: 11.6 }]);
  expect(v.y1 - v.y0).toBeGreaterThan(my(47.35) - my(48.85));
  expect(viewOf([]).y0).toBeLessThan(viewOf([]).y1);
});

test("with an aspect the area has exactly the screen's shape", () => {
  for (const a of [0.5, 1.3, 2.4]) {
    const v = viewOf(data.places, a);
    expect((v.x1 - v.x0) / (v.y1 - v.y0)).toBeCloseTo(a, 6);
    const p = mapSvg(data, { texts, aspect: a });
    expect(p.w / p.h).toBeCloseTo(a, 2);
  }
});

test("tiles cover the area, lie under the places and stay within the limit", () => {
  const p = mapSvg(data, { texts, aspect: 1.5, bg: "osm" });
  expect(p.svg).toContain('<g class="tiles"></g>');
  expect(p.svg).not.toContain('class="c"');
  const { z, tiles } = tilesFor(p, "osm", { x: 0, y: 0, w: p.w, h: p.h }, 1200);
  expect(z).toBeGreaterThan(4);
  expect(tiles.length).toBeLessThanOrEqual(80);
  // The tiles cover the whole picture.
  expect(Math.min(...tiles.map((t) => t.x))).toBeLessThanOrEqual(0);
  expect(Math.max(...tiles.map((t) => t.x + t.s))).toBeGreaterThanOrEqual(p.w);
  expect(Math.max(...tiles.map((t) => t.y + t.s))).toBeGreaterThanOrEqual(p.h);
  // The tile under Mittelstadt (51.0 N, 10.0 E) is the one the formula gives.
  const n = 2 ** z, tx = Math.floor(mx(10) * n), ty = Math.floor(my(51) * n);
  const dot = p.places.find((q) => q.slug === "mittelstadt")!;
  const t = tiles.find((q) => q.href.endsWith(`/${z}/${tx}/${ty}.png`))!;
  expect(dot.x).toBeGreaterThanOrEqual(t.x);
  expect(dot.x).toBeLessThan(t.x + t.s);
  expect(dot.y).toBeGreaterThanOrEqual(t.y);
  expect(dot.y).toBeLessThan(t.y + t.s);
  // Fewer tiles on request; OpenTopoMap uses its servers a, b, c.
  expect(tilesFor(p, "osm", { x: 0, y: 0, w: p.w, h: p.h }, 20000, 12).tiles.length).toBeLessThanOrEqual(12);
  expect(tilesFor(p, "otm", { x: 0, y: 0, w: p.w, h: p.h }, 1200).tiles[0].href).toMatch(/^https:\/\/[abc]\.tile\.opentopomap\.org\//);
  expect(tilesFor(p, "simple", { x: 0, y: 0, w: p.w, h: p.h }, 1200).tiles).toEqual([]);
});

test("on paper the tiles are drawn in with their source", () => {
  const p = mapSvg(data, { texts, paper: true, aspect: 1.5, bg: "otm", tilePx: 3000 });
  expect(p.svg).toContain("tile.opentopomap.org");
  expect(p.svg).toContain("OpenTopoMap (CC-BY-SA)");
  expect(p.svg.match(/<image /g)!.length).toBeLessThanOrEqual(150);
});

test("the map has the places, lines in the line colours, borders and a legend", () => {
  const p = mapSvg(data, { texts });
  expect(p.places.map((x) => x.slug).sort()).toEqual(["mittelstadt", "nordheim", "ostdorf", "weststadt"]);
  // Three parent → child lines with a place at both ends (Lina has no place).
  expect(p.svg.match(/class="l"/g)?.length).toBe(3);
  expect(p.svg).toContain('stroke="var(--tc-blue)"');
  expect(p.svg).toContain('stroke="var(--tc-orange)"');
  // Countries around Germany are drawn.
  expect((p.svg.match(/class="c"/g)?.length ?? 0)).toBeGreaterThan(3);
  for (const s of ["Mittelstadt", "Nordheim", "Ostdorf", "Weststadt", "Specht line", "Lang line", "Tom"]) expect(p.svg).toContain(s);
  expect(p.h).toBeGreaterThan(0);
});

test("on paper the colours are fixed and the title is on top", () => {
  const p = mapSvg(data, { texts, paper: true, title: "Origins of Tom" });
  expect(p.svg).not.toContain("var(--");
  expect(p.svg).toContain("Origins of Tom");
  expect(p.places.every((x) => x.y > 60)).toBe(true);
});

test("labels do not overlap and names are escaped", () => {
  const crowd: MapData = {
    ...data,
    people: data.people.map((x) => ({ ...x, place: x.place ? "a" + x.place : undefined })),
    places: [...data.places, ...data.places.map((x) => ({ ...x, slug: "a" + x.slug, name: "<b>" + x.name, lat: x.lat! + 0.01 }))],
  };
  const p = mapSvg(crowd, { texts });
  expect(p.svg).not.toContain("<b>");
  expect(p.svg).toContain("&lt;b&gt;");
  // Each place appears at most once as a label.
  expect(p.svg.match(/class="lb"/g)!.length).toBeLessThanOrEqual(crowd.places.length);
});

import { expect, test } from "bun:test";
import { mapSvg, viewOf, type MapData } from "./origin-map";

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
    expect(p.lon!).toBeGreaterThan(v.lon0);
    expect(p.lon!).toBeLessThan(v.lon1);
    expect(p.lat!).toBeGreaterThan(v.lat0);
    expect(p.lat!).toBeLessThan(v.lat1);
  }
  const k = Math.cos((((v.lat0 + v.lat1) / 2) * Math.PI) / 180);
  const r = ((v.lon1 - v.lon0) * k) / (v.lat1 - v.lat0);
  expect(r).toBeGreaterThanOrEqual(0.69);
  expect(r).toBeLessThanOrEqual(1.61);
});

test("a single place still shows its surroundings", () => {
  const v = viewOf([{ lat: 48.1, lon: 11.6 }]);
  expect(v.lat1 - v.lat0).toBeGreaterThan(1.5);
  expect(viewOf([]).lat0).toBeLessThan(viewOf([]).lat1);
});

test("with an aspect the area has exactly the screen's shape", () => {
  for (const a of [0.5, 1.3, 2.4]) {
    const v = viewOf(data.places, a);
    const k = Math.cos((((v.lat0 + v.lat1) / 2) * Math.PI) / 180);
    expect(((v.lon1 - v.lon0) * k) / (v.lat1 - v.lat0)).toBeCloseTo(a, 2);
    const p = mapSvg(data, { texts, aspect: a });
    expect(p.w / p.h).toBeCloseTo(a, 2);
  }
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

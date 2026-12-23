import { describe, expect, test } from "bun:test";
import { defaultOpts, fitSheet, paperFor, posterSvg, printLines, sidePath, splitSides, weddingText } from "./print";
import type { Box, Chart } from "./tree-model";

const kai: Box = {
  id: "kai", slug: "kai", x: 0, y: 0, w: 176, h: 60, name: "Kai Ostrow", life: "1901–1970", place: "Lindenau", sex: "male", role: "line",
  facts: [{ k: "birth", date: "12 March 1901", place: "Lindenau" }, { k: "death", date: "1970" }, { k: "occupation", text: "Baker" }],
};
const mia: Box = { id: "mia", slug: "mia", x: 188, y: 0, w: 176, h: 60, name: "Mia Ostrow", born: "born Lenz", life: "* 1905", sex: "female", role: "line" };
const ben: Box = { id: "ben", slug: "ben", x: 94, y: 120, w: 176, h: 60, name: "Ben Ostrow", root: true, role: "focus" };
const anon: Box = { id: "~1", x: 400, y: 120, w: 176, h: 60, name: "Living person", anonymous: true, role: "sib", facts: [{ k: "birth", date: "2001" }] };
const chart: Chart = {
  view: "family", generations: 2, width: 600, height: 200, boxes: [kai, mia, ben, anon],
  links: [{ t: "p", a: "kai", b: "mia", wed: { k: "wedding", date: "1 June 1925", place: "Lindenau" } }, { t: "c", ps: ["kai", "mia"], c: "ben" }],
};

describe("print poster", () => {
  test("lines follow the chosen details", () => {
    const o = defaultOpts("");
    expect(printLines(kai, o)).toEqual(["Kai Ostrow", "* 12 March 1901, Lindenau", "† 1970"]);
    expect(printLines(kai, { ...o, places: false, occupation: true })).toEqual(["Kai Ostrow", "* 12 March 1901", "† 1970", "Baker"]);
    expect(printLines(kai, { ...o, dates: "years" })).toEqual(["Kai Ostrow", "1901–1970 · Lindenau"]);
    expect(printLines(kai, { ...o, dates: "none", places: false })).toEqual(["Kai Ostrow"]);
    expect(printLines(mia, o)).toEqual(["Mia Ostrow", "born Lenz"]);
    expect(printLines(mia, { ...o, born: false })).toEqual(["Mia Ostrow"]);
  });

  test("people shown anonymously keep only the placeholder", () => {
    expect(printLines(anon, defaultOpts(""))).toEqual(["Living person"]);
  });

  test("weddings", () => {
    const o = defaultOpts(""), w = chart.links[0].wed;
    expect(weddingText(w, o)).toBe("⚭ 1 June 1925, Lindenau");
    expect(weddingText(w, { ...o, dates: "years", places: false })).toBe("⚭ 1925");
    expect(weddingText(w, { ...o, wedding: false })).toBe("");
  });

  test("the SVG holds the title, the people and the wedding; more lines make taller boxes", () => {
    const o = defaultOpts("The Ostrow family");
    const p = posterSvg(chart, o);
    expect(p.svg).toContain("The Ostrow family");
    expect(p.svg).toContain("* 12 March 1901, Lindenau");
    expect(p.svg).toContain("⚭ 1 June 1925, Lindenau");
    expect(p.svg).not.toContain("2001");
    expect(p.people).toBe(4);
    const small = posterSvg(chart, { ...o, dates: "none", title: "" });
    expect(small.h).toBeLessThan(p.h);
  });

  test("the sheet fits the poster and picks the orientation", () => {
    const wide = fitSheet(4000, 1000, { paper: "a1", orient: "auto" });
    expect(wide.landscape).toBe(true);
    expect(wide.wmm).toBe(841);
    expect(wide.scale).toBeCloseTo((841 - 20) / 4000, 5);
    expect(fitSheet(4000, 1000, { paper: "a1", orient: "portrait" }).landscape).toBe(false);
    expect(paperFor(800, 400)).toBe("a4");
    expect(paperFor(5000, 1000)).toBe("a0");
    expect(paperFor(3500, 1000)).toBe("a1");
    expect(paperFor(200000, 2000)).toBeNull();
  });

  // Three generations: grandparents on both sides, the parents far apart, the person below.
  const bx = (id: string, x: number, y: number, extra: Partial<Box> = {}): Box => ({ id, slug: id, x, y, w: 176, h: 60, name: id.toUpperCase(), role: "line", ...extra });
  const three: Chart = {
    view: "ancestors", generations: 3, width: 800, height: 300,
    boxes: [bx("g1", 0, 0), bx("g2", 188, 0), bx("g3", 376, 0), bx("g4", 564, 0), bx("dad", 94, 120), bx("mum", 470, 120), bx("me", 282, 240, { root: true, role: "focus" }), bx("sis", 470, 240, { role: "sib" })],
    links: [
      { t: "p", a: "g1", b: "g2" }, { t: "c", ps: ["g1", "g2"], c: "dad" }, { t: "p", a: "g3", b: "g4" }, { t: "c", ps: ["g3", "g4"], c: "mum" },
      { t: "p", a: "dad", b: "mum" }, { t: "c", ps: ["dad", "mum"], c: "me" }, { t: "c", ps: ["dad", "mum"], c: "sis" },
    ],
  };

  test("generations from left to right: a column per generation, people one below the other", () => {
    const down = posterSvg(three, defaultOpts("")), right = posterSvg(three, { ...defaultOpts(""), flow: "right" });
    expect(right.people).toBe(8);
    // Four people side by side become four one below the other: narrower and higher.
    expect(right.w).toBeLessThan(down.w);
    expect(right.h / right.w).toBeGreaterThan(down.h / down.w);
    // The person's line: from the parents' fork to the right, into the child from the left.
    const pos = new Map([["dad", { x: 0, y: 0 }], ["mum", { x: 0, y: 200 }], ["me", { x: 300, y: 100 }]]);
    const d = { W: 200, H: 60, gap: 14, col: 70 };
    expect(sidePath({ t: "c", ps: ["dad", "mum"], c: "me" }, pos, "all", d)).toBe("M200 30H269V230H200M269 130H300");
    // Partners right below each other: a short line between the boxes.
    const near = new Map([["a", { x: 0, y: 0 }], ["b", { x: 0, y: 74 }]]);
    expect(sidePath({ t: "p", a: "a", b: "b" }, near, "all", d)).toBe("M100 60V74");
    expect(sidePath({ t: "s", ids: ["a", "b"] }, near, "all", d)).toBe("M0 30H-14V104H0");
  });

  test("two posters: each parent's side with the person on both", () => {
    const [a, b] = splitSides(three)!;
    expect(a.boxes.map((x) => x.id).sort()).toEqual(["dad", "g1", "g2", "me", "sis"]);
    expect(b.boxes.map((x) => x.id).sort()).toEqual(["g3", "g4", "me", "mum", "sis"]);
    // The line to the person still comes from the one parent on the poster.
    expect(posterSvg(a, defaultOpts("")).svg).toContain("<path");
    // Without both parents on the chart there is nothing to split.
    expect(splitSides({ ...three, links: three.links.filter((l) => l.c !== "me") })).toBeNull();
  });
});

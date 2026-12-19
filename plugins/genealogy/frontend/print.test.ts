import { describe, expect, test } from "bun:test";
import { defaultOpts, fitSheet, paperFor, posterSvg, printLines, weddingText } from "./print";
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
});

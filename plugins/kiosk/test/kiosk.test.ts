// Run from the repository root: bun test plugins/kiosk
import { expect, test } from "bun:test";
import { de, en, formatDate, refreshOf, scaleOf, translator } from "../frontend/i18n";

// kiosk.ts needs a browser (Lit elements, wake lock); its helpers are tested here.

test("both languages have the same texts and placeholders", () => {
  expect(Object.keys(de).sort()).toEqual(Object.keys(en).sort());
  const vars = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
  for (const k of Object.keys(en) as (keyof typeof en)[]) expect([k, ...vars(de[k])]).toEqual([k, ...vars(en[k])]);
  expect(translator("de-DE")("kiosk.as_of", { date: "x" })).toBe("Stand x");
});

test("query parameters", () => {
  const q = (s: string) => new URLSearchParams(s);
  expect(scaleOf(q("scale=1.4"))).toBe(1.4);
  expect(scaleOf(q("scale=9"))).toBeUndefined();
  expect(scaleOf(q("scale=abc"))).toBeUndefined();
  expect(scaleOf(q(""))).toBeUndefined();
  expect(scaleOf(undefined)).toBeUndefined();
  expect(refreshOf(q("refresh=15"))).toBe(15);
  expect(refreshOf(q("refresh=0"))).toBe(10);
  expect(refreshOf(q("refresh=1000"))).toBe(240);
  expect(refreshOf(undefined)).toBe(10);
});

test("dates", () => {
  expect(formatDate(new Date(2026, 5, 15, 10, 0), "en")).toBe("15 Jun 2026, 10:00");
});

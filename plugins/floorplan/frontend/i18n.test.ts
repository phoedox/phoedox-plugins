/// <reference types="bun" />
import { expect, test } from "bun:test";
import { de, en, translator } from "./i18n";

test("both languages have the same texts and placeholders", () => {
  expect(Object.keys(de).sort()).toEqual(Object.keys(en).sort());
  const vars = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
  for (const k of Object.keys(en) as (keyof typeof en)[]) expect([k, ...vars(de[k])]).toEqual([k, ...vars(en[k])]);
});

test("translation with placeholders and singular", () => {
  expect(translator("de-DE")("plan.area", { area: 12 })).toBe("Fläche: 12 m²");
  expect(translator("en")("plan3d.rooms", { count: 1 })).toBe("1 room");
  expect(translator("fr")("plan3d.rooms", { count: 3 })).toBe("3 rooms");
});

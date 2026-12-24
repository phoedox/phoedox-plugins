/// <reference types="bun" />
import { describe, expect, test } from "bun:test";
import { expandable, handleLabel, handleRect, linkPath, neighbour, readSpec, specText, toggleLists, W, type Box } from "./tree-model";

describe("block format", () => {
  test("reads view, generations and branches like the backend", () => {
    const s = readSpec("@anna\nansicht: familie\ngenerationen: 3\nopen: @georg siblings, @karl kinder\nclosed: @anna parents\noffen: @x\ntitle: Annas Familie");
    expect(s.root).toBe("anna");
    expect(s.view).toBe("family");
    expect(s.gens).toBe(3);
    expect(s.title).toBe("Annas Familie");
    expect(s.toggles).toEqual({ georg: { siblings: true }, karl: { children: true }, anna: { parents: false }, x: { parents: true, siblings: true, children: true } });
  });

  test("ignores broken branch items", () => {
    expect(readSpec("@a\nopen: georg cousins, @b siblings extra").toggles).toEqual({});
  });

  test("writes a view back as block text", () => {
    const s = readSpec("@anna\nview: family\ngenerations: 3\nopen: @georg siblings\nclosed: @anna parents");
    expect(specText(s)).toBe("@anna\nview: family\ngenerations: 3\nopen: @georg siblings\nclosed: @anna parents");
    expect(readSpec(specText(s))).toEqual(s);
    expect(toggleLists(s.toggles)).toEqual({ open: ["@georg siblings"], closed: ["@anna parents"] });
  });

  test("old blocks keep their meaning", () => {
    const s = readSpec("@lena\nview: descendants");
    expect(s.view).toBe("descendants");
    expect(s.gens).toBe(4);
    expect(readSpec("@lena").view).toBe("ancestors");
  });
});

describe("handles", () => {
  test("labels and places", () => {
    expect(handleLabel({ act: "up" })).toBe("+");
    expect(handleLabel({ act: "sibs", n: 3 })).toBe("+3");
    expect(handleLabel({ act: "down", open: true, n: 2 })).toBe("−");
    expect(handleLabel({ act: "tree" })).toBe("↑");
    expect(handleRect({ act: "sibs", n: 3 }, "right").x).toBe(W - 8);
    expect(handleRect({ act: "sibs", n: 3 }, "left").x).toBeLessThan(0);
  });
});

describe("links and keys", () => {
  const box = (id: string, x: number, y: number): Box => ({ id, slug: id, x, y, w: W, h: 60, name: id, role: "line" });
  const boxes = [box("f", 0, 0), box("m", 188, 0), box("c", 94, 120), box("s", 300, 120)];
  const links = [{ t: "p" as const, a: "f", b: "m" }, { t: "c" as const, ps: ["f", "m"], c: "c" }];
  const pos = new Map(boxes.map((b) => [b.id, { x: b.x, y: b.y }]));

  test("a couple side by side: straight line, children from between them", () => {
    expect(linkPath(links[0], pos)).toBe("M176 30H188");
    expect(linkPath(links[1], pos)).toBe("M182 30V94H182M182 94V120");
  });

  test("far apart: a bracket above", () => {
    const far = new Map(pos);
    far.set("m", { x: 600, y: 0 });
    expect(linkPath(links[0], far)).toBe("M158 0V-11H618V0");
  });

  test("far apart: the child hangs from a fork of both parents", () => {
    const far = new Map(pos);
    far.set("m", { x: 600, y: 0 });
    far.set("c", { x: 300, y: 120 });
    expect(linkPath(links[1], far)).toBe("M88 60V94H688V60M388 94V120");
    far.set("c", { x: 800, y: 120 });
    expect(linkPath(links[1], far)).toBe("M88 60V94H688V60M688 94H888M888 94V120");
  });

  test("arrow keys walk the family", () => {
    expect(neighbour(boxes, links, "c", "ArrowUp")).toBe("f");
    expect(neighbour(boxes, links, "f", "ArrowDown")).toBe("c");
    expect(neighbour(boxes, links, "c", "ArrowRight")).toBe("s");
    expect(neighbour(boxes, links, "c", "ArrowLeft")).toBeNull();
  });
});

test("expand all stays within the chosen generations", () => {
  const box = (id: string, row: number, handles: { act: string; open?: boolean }[], root = false) =>
    ({ id, slug: id, x: 0, y: 500 + row * 120, w: 176, h: 60, name: id, role: "line", root, handles }) as never;
  const ch = {
    view: "family", generations: 3, width: 0, height: 0, links: [],
    boxes: [
      box("me", 0, [{ act: "sibs" }, { act: "down", open: true }], true),
      box("grandpa", -2, [{ act: "up" }, { act: "sibs" }]),
      box("dad", -1, [{ act: "sibs" }]),
      box("aunt", -1, [{ act: "down" }]),
      box("cousin", 0, [{ act: "down" }]),
      box("grandchild", 2, [{ act: "down" }]),
      box("inlaw", 0, [{ act: "up" }]),
    ],
  } as never;
  expect(expandable(ch, 3)).toEqual([
    ["me", "siblings"], ["grandpa", "siblings"], ["dad", "siblings"], ["aunt", "children"], ["cousin", "children"], ["inlaw", "parents"],
  ]);
  // One more generation opens the grandfather's parents too.
  expect(expandable(ch, 4)).toContainEqual(["grandpa", "parents"]);
  // Descendants: nothing above the person.
  expect(expandable({ ...(ch as object), view: "descendants" } as never, 3)).not.toContainEqual(["inlaw", "parents"]);
});

test("side of the start person", () => {
  const s = readSpec("@anna\nview: family\nseite: mütterlicherseits");
  expect(s.side).toBe("mother");
  expect(specText(s)).toContain("side: mother");
  expect(readSpec("@anna").side).toBe("");
  expect(specText(readSpec("@anna"))).not.toContain("side:");
});

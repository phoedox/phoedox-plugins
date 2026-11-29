// Run from the repository root: bun test plugins/tree
import { describe, expect, test } from "bun:test";
import { boxLabel, textsFor, treeList, treeSVG, type Tree } from "../frontend/layout";

const tree: Tree = {
  title: "Home network", relation: "wired_to", width: 316, height: 134,
  boxes: [
    { slug: "router", name: "Router", kind: "router", status: "ok", x: 83, y: 0, w: 150, h: 44, parent: -1, depth: 0 },
    { slug: "sw1", name: "Switch <office>", kind: "switch", x: 0, y: 90, w: 150, h: 44, parent: 0, depth: 1 },
    { slug: "nas", name: "NAS", kind: "server", status: "down", x: 166, y: 90, w: 150, h: 44, parent: 0, depth: 1 },
  ],
};

describe("tree", () => {
  test("picture: one link per box, elbow lines, escaped names", () => {
    const svg = treeSVG(tree, "home", textsFor("en"));
    expect(svg.match(/<a /g)?.length).toBe(3);
    expect(svg.match(/<path /g)?.length).toBe(2);
    expect(svg).toContain('href="/p/home/e/nas" data-slug="nas"');
    expect(svg).toContain("Switch &lt;office&gt;");
    expect(svg).toContain("server · Down");
    expect(svg).not.toContain("<script");
  });

  test("labels and the list for screen readers", () => {
    const de = textsFor("de");
    expect(boxLabel(tree.boxes[2], de)).toBe("NAS (server, Ausgefallen)");
    expect(boxLabel(tree.boxes[1], de)).toBe("Switch <office> (switch)");
    expect(treeList(tree, de)).toBe("<ul><li>Router (router, OK)<ul><li>Switch &lt;office&gt; (switch)</li><li>NAS (server, Ausgefallen)</li></ul></li></ul>");
    expect(de.empty("wired_to")).toContain("„wired_to“");
  });
});

/// <reference types="bun" />
import { expect, test } from "bun:test";
import { deviceSlug, findRoom, parsePlanBlock, planDevices, statusOf } from "./block";
import { normalizePlan } from "./floorplan";

test("floor plan sources", () => {
  expect(parsePlanBlock("plan: erdgeschoss\nroom: Küche\ndevices: nein")).toEqual({ plan: "erdgeschoss", room: "Küche", title: "", devices: false });
  expect(parsePlanBlock("erdgeschoss")?.plan).toBe("erdgeschoss");
  expect(parsePlanBlock("Grundriss: og\nTitel: Oben\n# comment\nGeräte: ja")).toEqual({ plan: "og", room: "", title: "Oben", devices: true });
  expect(parsePlanBlock("room: Küche")).toBeUndefined();
  expect(parsePlanBlock("plan: Not A Slug")).toBeUndefined();
});

test("rooms and their devices", () => {
  const plan = normalizePlan({
    width: 10000, height: 8000,
    rooms: [{ id: "k", name: "Küche", points: [[0, 0], [4000, 0], [4000, 4000], [0, 4000]] }, { id: "b", name: "Bad", entity: "bad", points: [[4000, 0], [8000, 0], [8000, 4000], [4000, 4000]] }],
    devices: [{ id: "d1", entity: "herd", x: 1000, y: 1000 }, { id: "d2", entity: "waschmaschine", x: 5000, y: 1000 }, { id: "d3", entity: "herd", x: 2000, y: 1000 }],
    walls: [{ id: "w", a: [0, 0], b: [8000, 0], thickness: 120 }], openings: [{ id: "o", wall: "w", kind: "window", offset: 2000, width: 1200 }],
  });
  const kitchen = findRoom(plan, "küche")!;
  expect(kitchen.id).toBe("k");
  expect(findRoom(plan, "@bad")!.id).toBe("b");
  expect(findRoom(plan, "Keller")).toBeUndefined();
  expect(planDevices(plan, kitchen).map((d) => d.entity)).toEqual(["herd"]); // each entry once
  expect(planDevices(plan).map((d) => d.entity)).toEqual(["herd", "waschmaschine"]);
});

test("device status and slugs of the backend's picture", () => {
  // The colours of render.go's StatusColor.
  expect(statusOf("var(--good,var(--tc-green))")).toBe("ok");
  expect(statusOf("var(--warn,var(--tc-yellow))")).toBe("warn");
  expect(statusOf("var(--bad,var(--tc-red))")).toBe("down");
  expect(statusOf("var(--muted)")).toBe("unknown");
  expect(deviceSlug("dev-nas-1")).toBe("nas-1");
  expect(deviceSlug("dev-")).toBe("");
  expect(deviceSlug("dev-../x")).toBe("");
  expect(deviceSlug("room-1")).toBe("");
});

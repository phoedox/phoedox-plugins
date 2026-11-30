/// <reference types="bun" />
import { describe, expect, test } from "bun:test";
import { area, areaM2, calibrate, clampOpening, inside, labelPoint, nearestWall, normalizePlan, onWall, openingSpan, orthogonal, planForSave, roomAt, roomsLargestFirst, snap, snapToEnds, wallOutline, type Pt } from "./floorplan";

const sq = (x: number, y: number, w: number, h: number): Pt[] => [[x, y], [x + w, y], [x + w, y + h], [x, y + h]];

describe("floor plan geometry", () => {
  test("area and m²", () => {
    expect(area(sq(0, 0, 4000, 3000))).toBe(12e6);
    expect(areaM2(sq(0, 0, 4000, 3000))).toBe(12);
    expect(areaM2([[0, 0], [4, 0], [4, 1], [1, 1], [1, 4], [0, 4]].map(([x, y]) => [x * 1000, y * 1000] as Pt))).toBe(7);
  });
  test("inside and smallest room", () => {
    const plan = normalizePlan({ rooms: [{ id: "a", name: "Haus", points: sq(0, 0, 10000, 10000) }, { id: "b", name: "Bad", points: sq(1000, 1000, 2000, 2000) }] });
    expect(inside(500, 500, plan.rooms[0].points)).toBe(true);
    expect(roomAt(plan, 1500, 1500)?.id).toBe("b");
    expect(roomAt(plan, 5000, 5000)?.id).toBe("a");
    expect(roomAt(plan, 20000, 1)).toBeUndefined();
  });
  test("label point stays inside an L", () => {
    const l: Pt[] = [[0, 0], [4000, 0], [4000, 1000], [1000, 1000], [1000, 4000], [0, 4000]];
    const [x, y] = labelPoint(l);
    expect(inside(x, y, l)).toBe(true);
  });
  test("snap, orthogonal and calibration", () => {
    expect(snap(1234, 100)).toBe(1200);
    expect(snap(1234.4, 0)).toBe(1234);
    expect(orthogonal([0, 0], [500, 40])).toEqual([500, 0]);
    expect(orthogonal([0, 0], [40, 500])).toEqual([0, 500]);
    expect(calibrate(20000, 2000, 3000)).toBe(30000);
    expect(calibrate(20000, 0, 3000)).toBe(20000);
  });
  test("defaults", () => {
    const p = normalizePlan(undefined);
    expect([p.width, p.height, p.rooms.length]).toEqual([20000, 15000, 0]);
  });
});

describe("walls and drawing order", () => {
  const base = normalizePlan({
    rooms: [{ id: "r1", name: "Big", points: [[0, 0], [5000, 0], [5000, 5000], [0, 5000]] }, { id: "r0", name: "Small", points: [[0, 0], [1000, 0], [1000, 1000], [0, 1000]] }],
    walls: [{ id: "w1", a: [0, 0], b: [4000, 0], thickness: 0 }],
    openings: [{ id: "o1", wall: "w1", kind: "door", offset: 1000, width: 900 }],
  });

  test("defaults and save shape", () => {
    expect(base.walls[0].thickness).toBe(120);
    expect(planForSave(normalizePlan(undefined))).not.toHaveProperty("walls");
  });

  test("wall geometry", () => {
    const w = base.walls[0];
    expect(onWall(w, [1000, 300])).toEqual({ offset: 1000, dist: 300, at: [1000, 0] });
    expect(onWall(w, [-500, 0]).offset).toBe(0);
    expect(nearestWall(base, [2000, 100], 50)?.wall.id).toBe("w1");
    expect(nearestWall(base, [2000, 500], 50)).toBeUndefined();
    expect(clampOpening(4000, 100, 900)).toBe(450);
    expect(openingSpan(w, base.openings[0])).toEqual([[550, 0], [1450, 0]]);
    expect(wallOutline(w)).toEqual([[0, 60], [4000, 60], [4000, -60], [0, -60]]);
    expect(snapToEnds(base, [3950, 30], 100)).toEqual([4000, 0]);
  });

  test("rooms are drawn largest first, whatever order the draft has", () => {
    expect(roomsLargestFirst(base.rooms).map((r) => r.id)).toEqual(["r1", "r0"]);
    expect(roomsLargestFirst([...base.rooms].reverse()).map((r) => r.id)).toEqual(["r1", "r0"]);
    // Equal areas keep a stable order by id.
    const same = normalizePlan({ rooms: [{ id: "b", name: "B", points: sq(0, 0, 1000, 1000) }, { id: "a", name: "A", points: sq(5000, 0, 1000, 1000) }] });
    expect(roomsLargestFirst(same.rooms).map((r) => r.id)).toEqual(["a", "b"]);
    expect(base.rooms.map((r) => r.id)).toEqual(["r1", "r0"]); // not changed in place
  });

  test("save shape keeps the plan's own fields", () => {
    const p = normalizePlan({ description: "Ground floor", floor: "eg", rooms: base.rooms, walls: base.walls });
    const out = planForSave(p);
    expect(out).toMatchObject({ description: "Ground floor", floor: "eg", width: 20000, height: 15000 });
    expect(out.walls).toHaveLength(1);
    expect(out).not.toHaveProperty("cables");
    expect(normalizePlan(out)).toEqual(p);
  });
});

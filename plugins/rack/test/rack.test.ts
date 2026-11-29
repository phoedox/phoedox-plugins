// Run from the repository root: bun test plugins/rack
import { describe, expect, test } from "bun:test";
import { deviceLabel, slotLabel, statusColor, textsFor } from "../frontend/layout";

describe("rack", () => {
  test("labels and texts", () => {
    const de = textsFor("de-AT"), en = textsFor("en");
    expect(deviceLabel({ slug: "nas", name: "NAS", kind: "server", u: 3, height: 2, status: "down" }, de)).toBe("NAS · U3–4 · Ausgefallen");
    expect(deviceLabel({ slug: "p", name: "Patch", kind: "device", height: 1 }, en)).toBe("Patch");
    expect(deviceLabel({ slug: "s", name: "Switch", kind: "switch", u: 12, height: 1, status: "unknown" }, en)).toBe("Switch · U12");
    expect(slotLabel({ top: 4, bottom: 3 })).toBe("4–3");
    expect(slotLabel({ top: 7, bottom: 7 })).toBe("7");
    expect(en.units(42)).toBe("42 U");
    expect(de.units(12)).toBe("12 HE");
  });

  test("status colours follow the status tiles", () => {
    expect(statusColor("ok")).toContain("--good");
    expect(statusColor("warn")).toContain("--signal");
    expect(statusColor("down")).toContain("--bad");
    expect(statusColor(undefined)).toBe("var(--line)");
  });
});

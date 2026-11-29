// Types and texts of the rack block, without Lit (tested with bun).

export interface Device { slug: string; name: string; kind: string; u?: number; height: number; status?: string }
export interface Slot { top: number; bottom: number; device?: Device; conflict?: boolean }
export interface Rack { slug: string; name: string; title?: string; units: number; slots: Slot[]; unplaced: Device[]; conflicts: string[]; devices: number; missing?: string }

export const texts = {
  en: {
    units: (n: number) => `${n} U`, empty: "No devices yet. Connect devices with “mounted in” this rack.",
    unplaced: (n: number) => `${n} device(s) without a position – enter the lowest height unit on the relation.`,
    conflict: "Two devices take the same height units.", missing: (s: string) => `There is no entry “${s}”.`,
    status: { ok: "OK", warn: "Warning", down: "Down", unknown: "" } as Record<string, string>,
  },
  de: {
    units: (n: number) => `${n} HE`, empty: "Noch keine Geräte. Verbinde Geräte mit „eingebaut in“ diesem Schrank.",
    unplaced: (n: number) => `${n} Gerät(e) ohne Position – trage die unterste Höheneinheit an der Beziehung ein.`,
    conflict: "Zwei Geräte belegen dieselben Höheneinheiten.", missing: (s: string) => `Es gibt keinen Eintrag „${s}“.`,
    status: { ok: "OK", warn: "Warnung", down: "Ausgefallen", unknown: "" } as Record<string, string>,
  },
};
export type Texts = (typeof texts)["en"];
export const textsFor = (locale: string): Texts => (locale.toLowerCase().startsWith("de") ? texts.de : texts.en);

/** Status colour of a device (the same as the status tiles). */
export const statusColor = (s?: string) => (s === "ok" ? "var(--good, var(--tc-green))" : s === "warn" ? "var(--signal, var(--tc-yellow))" : s === "down" || s === "fail" ? "var(--bad, var(--tc-red))" : "var(--line)");

/** "U3" or "U3–4" plus the status, for titles and screen readers. */
export function deviceLabel(d: Device, t: Texts): string {
  const range = d.u ? ` · U${d.u}${d.height > 1 ? `–${d.u + d.height - 1}` : ""}` : "";
  const st = d.status ? t.status[d.status] : "";
  return `${d.name}${range}${st ? ` · ${st}` : ""}`;
}

/** Units the slot spans and its label ("12" or "4–3"). */
export const slotLabel = (s: Slot) => (s.top === s.bottom ? String(s.top) : `${s.top}–${s.bottom}`);

// Texts of the wall display in English and German (taken over from the
// Phoedox web app, keys kiosk.*). Placeholders look like {name}.

export const en = {
  "kiosk.as_of": "As of {date}",
  "kiosk.leave": "Leave wall display",
  "kiosk.no_page": "No page given. Open the wall display from a page with the “Open as wall display” button.",
};

export const de: Record<Key, string> = {
  "kiosk.as_of": "Stand {date}",
  "kiosk.leave": "Wanddisplay verlassen",
  "kiosk.no_page": "Keine Seite angegeben. Öffne das Wanddisplay auf einer Seite mit der Schaltfläche „Als Wanddisplay öffnen“.",
};

export type Key = keyof typeof en;
export type Translate = (key: Key, vars?: Record<string, unknown>) => string;

/** The language for a locale ("de-DE" → de; everything else English). */
export const lang = (locale: string | undefined): "de" | "en" => ((locale ?? "").toLowerCase().startsWith("de") ? "de" : "en");

/** A translator for a locale. */
export function translator(locale: string | undefined): Translate {
  const table: Record<string, string> = lang(locale) === "de" ? de : en;
  return (key, vars = {}) => (table[key] ?? key).replace(/\{(\w+)\}/g, (m, name: string) => (name in vars ? String(vars[name]) : m));
}

/** Locale for dates and times ("de-DE" in German, else British English as in the app). */
export const dateLocale = (locale: string | undefined) => (lang(locale) === "de" ? "de-DE" : "en-GB");

/** Date and time, as the app shows them ("15 Jun 2026, 10:00"). */
export const formatDate = (d: Date, locale: string | undefined) => d.toLocaleString(dateLocale(locale), { dateStyle: "medium", timeStyle: "short" });

/** The clock of the bar in the interface language ("10:00 AM", "10:00"). */
export const formatTime = (d: Date, locale: string | undefined) => d.toLocaleTimeString(locale || undefined, { hour: "2-digit", minute: "2-digit" });

/** The text zoom from ?scale= (0.5–3), else undefined. */
export function scaleOf(params: URLSearchParams | undefined): number | undefined {
  const raw = params?.get("scale");
  const s = raw ? Number(raw) : NaN;
  return s >= 0.5 && s <= 3 ? s : undefined;
}

/** The reload interval in minutes from ?refresh= (1–240, default 10). */
export function refreshOf(params: URLSearchParams | undefined): number {
  return Math.min(Math.max(Number(params?.get("refresh")) || 10, 1), 240);
}

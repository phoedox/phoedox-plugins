// Texts of the household plugin in English and German (taken over from the
// Phoedox web app, keys house.*, offline.* and the few shared ones it used).
// Placeholders look like {name}; a key with "_one" is used when n is 1.

export const en = {
  "common.error": "Unknown error.",
  "common.loading": "Loading …",
  "common.name": "Name",
  "common.kind": "Kind",
  "attr.price": "Price",
  "attr.purchase_date": "Purchase date",
  "attr.warranty_until": "Warranty until",
  "house.title": "Household",
  "house.value": "Inventory value",
  "house.kwh_year": "Power per year",
  "house.cost_year": "Power cost per year",
  "house.expiring": "Warranties ending within 60 days",
  "house.price": "Electricity price",
  "house.price_hint": "Project owners change it under Project settings → Agents, plugins & webhooks → Plugins → Household.",
  "house.price_open": "Change",
  "house.failed": "The household overview could not be loaded.",
  "house.inventory": "Inventory and warranties",
  "house.year": "year",
  "house.cost_short": "Cost/year",
  "house.days_left": "{n} days left",
  "house.days_left_one": "1 day left",
  "house.expired": "expired",
  "house.empty": "No entries with price, purchase date, warranty or power yet. Add appliances or fill in these fields; attach receipts to the entry as files.",
  "house.access": "Access for tradespeople",
  "house.access_hint": "Creates links for the chosen pages that can be read without an account and expire after the chosen time. You can revoke them early in the project settings.",
  "house.pick_pages": "Choose at least one page.",
  "house.no_pages": "The project has no pages yet.",
  "house.access_label": "Tradesperson",
  "house.access_who": "For whom",
  "house.access_days": "Valid for",
  "house.days": "{n} days",
  "house.days_one": "1 day",
  "house.access_create": "Create links",
  "house.access_done": "{n} links created",
  "house.access_done_one": "1 link created",
  "house.folder": "Emergency and handover folder",
  "house.folder_hint": "Puts the chosen pages together into a printable document, e.g. emergency contacts, main shut-off valves and fuses. For a complete handover, use the project export in the settings.",
  "house.folder_print": "Open print view",
  "house.folder_title": "Emergency folder {project}",
  "house.folder_printed": "As of {date}",
  "house.wifi_title": "Guest Wi-Fi",
  "house.wifi_hint": "Creates a printable card with a QR code. The password is not stored.",
  "house.wifi_ssid": "Network name",
  "house.wifi_password": "Password",
  "house.wifi_security": "Security",
  "house.wifi_open": "open (no password)",
  "house.wifi_hidden": "hidden",
  "house.wifi_create": "Create card",
  "house.wifi_scan": "Scan with the phone camera to connect.",
  "house.print": "Print",
  "offline.download": "Download emergency copy (HTML)",
  "offline.hint": "All pages, decisions, boards, entries and images as a ZIP of plain HTML pages. They open in a browser without a server or internet – for a USB stick or the NAS, in case Phoedox itself is down. Contains only what you may read and no secrets of the project environment. Keep it safe.",
};

export const de: Record<Key, string> = {
  "common.error": "Unbekannter Fehler.",
  "common.loading": "Wird geladen …",
  "common.name": "Name",
  "common.kind": "Art",
  "attr.price": "Preis",
  "attr.purchase_date": "Kaufdatum",
  "attr.warranty_until": "Garantie bis",
  "house.title": "Haushalt",
  "house.value": "Inventarwert",
  "house.kwh_year": "Strom pro Jahr",
  "house.cost_year": "Stromkosten pro Jahr",
  "house.expiring": "Garantien enden in 60 Tagen",
  "house.price": "Strompreis",
  "house.price_hint": "Projektbesitzer ändern ihn unter Projekteinstellungen → Agenten, Plugins & Webhooks → Plugins → Haushalt.",
  "house.price_open": "Ändern",
  "house.failed": "Die Haushaltsübersicht konnte nicht geladen werden.",
  "house.inventory": "Inventar und Garantien",
  "house.year": "Jahr",
  "house.cost_short": "Kosten/Jahr",
  "house.days_left": "noch {n} Tage",
  "house.days_left_one": "noch 1 Tag",
  "house.expired": "abgelaufen",
  "house.empty": "Noch keine Einträge mit Preis, Kaufdatum, Garantie oder Leistung. Lege Haushaltsgeräte an oder ergänze diese Felder; Belege hängst du am Eintrag als Datei an.",
  "house.access": "Zugang für Handwerker",
  "house.access_hint": "Erzeugt für die gewählten Seiten Links, die ohne Konto lesbar sind und nach der gewählten Zeit ablaufen. Du kannst sie in den Projekteinstellungen vorzeitig widerrufen.",
  "house.pick_pages": "Wähle mindestens eine Seite.",
  "house.no_pages": "Das Projekt hat noch keine Seiten.",
  "house.access_label": "Handwerker",
  "house.access_who": "Für wen",
  "house.access_days": "Gültig",
  "house.days": "{n} Tage",
  "house.days_one": "1 Tag",
  "house.access_create": "Links erzeugen",
  "house.access_done": "{n} Links erzeugt",
  "house.access_done_one": "1 Link erzeugt",
  "house.folder": "Notfall- und Übergabemappe",
  "house.folder_hint": "Stellt die gewählten Seiten zu einem druckbaren Dokument zusammen, z. B. Notfallkontakte, Haupthähne und Sicherungen. Für eine vollständige Übergabe nutze den Projektexport in den Einstellungen.",
  "house.folder_print": "Druckansicht öffnen",
  "house.folder_title": "Notfallmappe {project}",
  "house.folder_printed": "Stand {date}",
  "house.wifi_title": "Gäste-WLAN",
  "house.wifi_hint": "Erzeugt eine druckbare Karte mit QR-Code. Das Passwort wird nicht gespeichert.",
  "house.wifi_ssid": "WLAN-Name",
  "house.wifi_password": "Passwort",
  "house.wifi_security": "Verschlüsselung",
  "house.wifi_open": "offen (ohne Passwort)",
  "house.wifi_hidden": "versteckt",
  "house.wifi_create": "Karte erstellen",
  "house.wifi_scan": "Mit der Handykamera scannen, um zu verbinden.",
  "house.print": "Drucken",
  "offline.download": "Notfallkopie herunterladen (HTML)",
  "offline.hint": "Alle Seiten, Entscheidungen, Boards, Einträge und Bilder als ZIP mit einfachen HTML-Seiten. Sie öffnen sich im Browser ohne Server und ohne Internet – für den USB-Stick oder das NAS, falls Phoedox selbst ausfällt. Enthält nur, was du lesen darfst, aber keine Geheimnisse der Projektumgebung. Sicher aufbewahren.",
};

export type Key = keyof typeof en;
export type Translate = (key: Key, vars?: Record<string, unknown>) => string;

/** The language for a locale ("de-DE" → de; everything else English). */
export const lang = (locale: string | undefined): "de" | "en" => ((locale ?? "").toLowerCase().startsWith("de") ? "de" : "en");

/** A translator for a locale. */
export function translator(locale: string | undefined): Translate {
  const table: Record<string, string> = lang(locale) === "de" ? de : en;
  return (key, vars = {}) => {
    const one = (vars.count ?? vars.n) === 1 ? table[`${key}_one`] : undefined;
    return (one ?? table[key] ?? key).replace(/\{(\w+)\}/g, (m, name: string) => (name in vars ? String(vars[name]) : m));
  };
}

/** Locale for numbers and dates ("de-DE" in German, else British English as in the app). */
export const numberLocale = (locale: string | undefined) => (lang(locale) === "de" ? "de-DE" : "en-GB");

/** A calendar day (YYYY-MM-DD or a timestamp) without time, as the app shows it. */
export function formatDay(iso: string, locale: string | undefined): string {
  if (!iso) return "";
  const d = /^\d{4}-\d{2}-\d{2}$/.test(iso) ? new Date(`${iso}T12:00:00`) : new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString(numberLocale(locale), { day: "numeric", month: "short", year: "numeric" });
}

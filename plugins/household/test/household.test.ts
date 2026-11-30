// Run from the repository root: bun test plugins/household
import { expect, test } from "bun:test";
import { de, en, formatDay, translator } from "../frontend/i18n";
import { docMarkdown, esc, printHTML, withoutTitle } from "../frontend/print";
import { wifiEscape, wifiPayload } from "../frontend/wifi";

// household.ts needs a browser (Lit elements); its helpers are tested here.

test("both languages have the same texts and placeholders", () => {
  expect(Object.keys(de).sort()).toEqual(Object.keys(en).sort());
  const vars = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
  for (const k of Object.keys(en) as (keyof typeof en)[]) expect([k, ...vars(de[k])]).toEqual([k, ...vars(en[k])]);
});

test("translation with placeholders and singular", () => {
  expect(translator("de-DE")("house.days_left", { n: 12 })).toBe("noch 12 Tage");
  expect(translator("en")("house.days_left", { n: 1 })).toBe("1 day left");
  expect(translator("fr")("house.access_done", { n: 3 })).toBe("3 links created");
  expect(formatDay("2026-06-15", "en")).toBe("15 Jun 2026");
  expect(formatDay("2026-06-15", "de")).toBe("15. Juni 2026");
  expect(formatDay("not a date", "en")).toBe("not a date");
});

test("Wi-Fi payload", () => {
  expect(wifiEscape(String.raw`a;b,c:d"e\f`)).toBe(String.raw`a\;b\,c\:d\"e\\f`);
  expect(wifiPayload("Home", "p;w", "WPA", false)).toBe(String.raw`WIFI:T:WPA;S:Home;P:p\;w;;`);
  expect(wifiPayload("Guests", "ignored", "nopass", true)).toBe("WIFI:T:nopass;S:Guests;H:true;;");
});

test("folder pages", () => {
  expect(withoutTitle("# Fuse box\n\nMain switch", "Fuse box")).toBe("Main switch");
  expect(withoutTitle("# Other\ntext", "Fuse box")).toBe("# Other\ntext");
  expect(docMarkdown({ type: "markdown", title: "A", content: { markdown: "# A\n\nhello" } })).toBe("hello");
  expect(docMarkdown({ type: "link", title: "Manual", content: { url: "https://example.org", description: "PDF" } })).toBe("https://example.org\n\nPDF");
  expect(docMarkdown({ type: "adr", title: "ADR", content: { decision: "We do it." } })).toBe("We do it.");
  expect(esc(`<b a="1">&`)).toBe("&lt;b a=&quot;1&quot;&gt;&amp;");
  const doc = printHTML("Folder <1>", "<p>x</p>", "Print", "https://example.org");
  expect(doc).toContain("<title>Folder &lt;1&gt;</title>");
  expect(doc).toContain(`<base href="https://example.org/">`);
});

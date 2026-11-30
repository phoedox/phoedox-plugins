// Printable documents of the household tab (emergency folder, guest Wi-Fi
// card). They open in a new tab from a blob, so the content never leaves the
// browser; the document has its own plain print style.

/** Escapes text for HTML. */
export const esc = (s: string) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

/** Drops a leading "# Title" line that repeats the page's title (as the app does). */
export function withoutTitle(md: string, title: string): string {
  const m = /^\s*#[ \t]+(.+?)[ \t#]*(?:\n|$)/.exec(md ?? "");
  const norm = (s: string) => s.replace(/[*_`]/g, "").trim().toLowerCase();
  return m && norm(m[1]) === norm(title) ? md.slice(m[0].length).replace(/^\s*\n/, "") : md ?? "";
}

/** The Markdown of a document for the folder: pages, links and decisions. */
export function docMarkdown(d: { type: string; title: string; content?: Record<string, unknown> }): string {
  const c = d.content ?? {};
  const s = (v: unknown) => (typeof v === "string" ? v : "");
  if (d.type === "markdown") return withoutTitle(s(c.markdown), d.title);
  if (d.type === "link") return `${s(c.url)}\n\n${s(c.description)}`;
  return s(c.decision) || s(c.description);
}

/** The whole printable HTML document. */
export function printHTML(title: string, body: string, printLabel: string, origin = ""): string {
  return `<!doctype html><html><head><meta charset="utf-8">${origin ? `<base href="${esc(origin)}/">` : ""}<title>${esc(title)}</title><style>
    body{font:15px/1.5 system-ui,sans-serif;max-width:780px;margin:24px auto;padding:0 16px;color:#111}
    h1{font-size:24px} h2{font-size:19px} section{page-break-after:always} section:last-child{page-break-after:auto}
    table{border-collapse:collapse} td,th{border:1px solid #bbb;padding:3px 6px} pre{white-space:pre-wrap;background:#f4f4f4;padding:8px}
    img{max-width:100%}
    .card{border:2px dashed #999;border-radius:12px;padding:18px;width:320px;text-align:center} .card svg{width:220px;height:220px}
    .muted{color:#555;font-size:13px} @media print{.noprint{display:none}}
  </style></head><body><p class="noprint"><button onclick="print()">${esc(printLabel)}</button></p>${body}</body></html>`;
}

/** Opens a printable document in a new tab. */
export function printDoc(title: string, body: string, printLabel: string) {
  const url = URL.createObjectURL(new Blob([printHTML(title, body, printLabel, location.origin)], { type: "text/html" }));
  window.open(url, "_blank", "noopener");
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}

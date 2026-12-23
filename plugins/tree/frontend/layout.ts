// Types, texts and the picture of the tree block, without Lit (tested with bun).

export interface Box { slug: string; name: string; kind: string; status?: string; x: number; y: number; w: number; h: number; parent: number; depth: number }
export interface Tree { title?: string; relation?: string; boxes: Box[]; width: number; height: number; truncated?: boolean; missing?: string }

export const texts = {
  en: {
    empty: (rel: string) => `Nothing is linked to the root via “${rel}”. Are relation and direction right?`,
    missing: (s: string) => `There is no entry “${s}”.`,
    more: (n: number) => `More entries than one tree shows (${n}).`,
    status: { ok: "OK", warn: "Warning", down: "Down", unknown: "" } as Record<string, string>,
  },
  de: {
    empty: (rel: string) => `Über „${rel}“ ist nichts mit der Wurzel verbunden. Stimmen Beziehung und Richtung?`,
    missing: (s: string) => `Es gibt keinen Eintrag „${s}“.`,
    more: (n: number) => `Mehr Einträge, als ein Baum zeigt (${n}).`,
    status: { ok: "OK", warn: "Warnung", down: "Ausgefallen", unknown: "" } as Record<string, string>,
  },
};
export type Texts = (typeof texts)["en"];
export const textsFor = (locale: string): Texts => (locale.toLowerCase().startsWith("de") ? texts.de : texts.en);

export const statusColor = (s?: string) => (s === "ok" ? "var(--good, var(--tc-green))" : s === "warn" ? "var(--signal, var(--tc-yellow))" : s === "down" || s === "fail" ? "var(--bad, var(--tc-red))" : "var(--line)");

const esc = (s: unknown) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);
const clip = (s: string, n: number) => ([...s].length > n ? `${[...s].slice(0, n - 1).join("")}…` : s);

/** Label of a box for screen readers and titles: name (kind, status). */
export function boxLabel(b: Box, t: Texts): string {
  const st = b.status ? t.status[b.status] : "";
  return `${b.name} (${b.kind}${st ? `, ${st}` : ""})`;
}

/**
 * The tree as SVG markup with one link per box (href to the entry, data-slug
 * for the click handler); the same picture as backend/tree.go draws.
 */
export function treeSVG(tree: Tree, project: string, t: Texts): string {
  const pad = 8;
  const links = tree.boxes.filter((b) => b.parent >= 0).map((b) => {
    const p = tree.boxes[b.parent];
    const x1 = p.x + p.w / 2, y1 = p.y + p.h, x2 = b.x + b.w / 2, y2 = b.y, my = (y1 + y2) / 2;
    return `<path d="M${x1} ${y1} V${my} H${x2} V${y2}" fill="none" style="stroke:var(--muted)" stroke-width="1.3"/>`;
  }).join("");
  const nodes = tree.boxes.map((b) => {
    const st = b.status ? t.status[b.status] : "";
    const inner = `<rect x="${b.x}" y="${b.y}" width="${b.w}" height="${b.h}" rx="8" style="rx:var(--radius, 8px);fill:var(--surface);stroke:var(--line)"/>` +
      `<rect x="${b.x}" y="${b.y + 6}" width="4" height="${b.h - 12}" rx="2" style="fill:${statusColor(b.status)}"/>` +
      `<text x="${b.x + b.w / 2}" y="${b.y + 19}" text-anchor="middle" style="font-size:13px;font-weight:600;fill:var(--fg)">${esc(clip(b.name, 20))}</text>` +
      `<text x="${b.x + b.w / 2}" y="${b.y + 35}" text-anchor="middle" style="font-size:11px;fill:var(--muted)">${esc(clip(`${b.kind}${st ? ` · ${st}` : ""}`, 24))}</text>`;
    return `<a href="${project ? `/p/${esc(project)}/e/${esc(b.slug)}` : "#"}" data-slug="${esc(b.slug)}" aria-label="${esc(boxLabel(b, t))}">${inner}</a>`;
  }).join("");
  const w = tree.width + 2 * pad, h = tree.height + 2 * pad;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${-pad} ${-pad} ${w} ${h}" width="${w}" height="${h}" style="font-family:var(--font-body,system-ui,sans-serif);max-width:none">${links}${nodes}</svg>`;
}

/** The tree as nested lists for screen readers (the picture is aria-hidden). */
export function treeList(tree: Tree, t: Texts): string {
  const kids = (i: number) => tree.boxes.map((b, k) => [b, k] as const).filter(([b]) => b.parent === i);
  const item = (i: number): string => {
    const c = kids(i);
    return `<li>${esc(boxLabel(tree.boxes[i], t))}${c.length ? `<ul>${c.map(([, k]) => item(k)).join("")}</ul>` : ""}</li>`;
  };
  return tree.boxes.length ? `<ul>${item(0)}</ul>` : "";
}

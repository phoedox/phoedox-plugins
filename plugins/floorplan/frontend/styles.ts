import { css } from "@phoedox/sdk";

/**
 * The few base styles of the Phoedox app the floor plan uses (buttons,
 * fields, links), since plugin elements render in their own shadow root.
 * Colours only from the app's theme tokens.
 */
export const base = css`
  :host { color: var(--fg); font-family: var(--font-body); }
  *, *::before, *::after { box-sizing: border-box; }
  a { color: var(--link, var(--accent)); }
  h3 { font-family: var(--font-display); line-height: 1.15; margin: 0; }
  .ico { display: inline-block; vertical-align: -3px; flex: none; }
  .muted { color: var(--muted); }
  button, .btn {
    font: inherit; font-weight: 600; font-size: 14px; display: inline-flex; align-items: center; gap: 6px;
    border-radius: var(--radius, 8px); padding: var(--ctl-py, 7px) 14px; border: 1px solid transparent; cursor: pointer; text-decoration: none;
    background: var(--btn-bg, var(--accent)); color: var(--btn-fg, var(--surface));
    transition: transform var(--dur-press) var(--ease-out), background-color var(--dur-fast) ease, border-color var(--dur-fast) ease;
  }
  button:active, .btn:active { transform: scale(0.97); }
  button.ghost, .btn.ghost { background: var(--btn-ghost-bg, var(--surface)); color: var(--btn-ghost-fg, var(--fg)); border-color: var(--line); }
  button.danger { background: var(--surface); color: var(--bad); border-color: var(--line); }
  button:disabled { opacity: 0.5; cursor: not-allowed; transform: none; }
  @media (hover: hover) and (pointer: fine) {
    button.ghost:hover, .btn.ghost:hover, button.danger:hover { border-color: var(--muted); }
  }
  :focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
  label.field { display: flex; flex-direction: column; gap: 4px; font-size: 13px; color: var(--muted); }
  input, select {
    font: inherit; font-size: 14px; color: var(--fg); background: var(--input-bg, var(--surface));
    border: 1px solid var(--input-border, var(--line)); border-radius: var(--radius, 8px); padding: var(--input-py, 8px) 10px; width: 100%;
  }
  input[type="checkbox"] { width: auto; accent-color: var(--accent); }
  .error { color: var(--bad); font-size: 13px; }
  .row { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
  @media (prefers-reduced-motion: reduce) { button:active, .btn:active { transform: none; } }
`;

/** Opens an entry or page of the project in the app; modified clicks keep the browser's own behaviour (new tab). */
export function follow(e: MouseEvent, open: () => void) {
  if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  open();
}

/** Lucide name in kebab case ("BrickWall" → "brick-wall"); kind icons of the model may come in either form. */
export const kebab = (name: string) => name.replace(/([a-z0-9])([A-Z])/g, "$1-$2").replace(/([A-Z])([A-Z][a-z])/g, "$1-$2").toLowerCase();

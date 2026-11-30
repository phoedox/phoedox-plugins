import { PhxElement, css, html, nothing } from "@phoedox/sdk";
import { formatDate, formatTime, refreshOf, scaleOf, translator, type Translate } from "./i18n";

type DocView = HTMLElement & { reload(): Promise<void> };
type WakeLock = { request(type: "screen"): Promise<{ release(): Promise<void> }> };

/**
 * Wall display (kiosk, moved from the Phoedox core, ADR-0087): one page full
 * screen without the app around it (/x/<project>/kiosk/<page>). It updates
 * live, keeps the screen awake and reloads now and then in case the
 * connection was lost. ?scale=1.4 enlarges the text, ?refresh=15 sets the
 * reload in minutes. The host loads the project and sets project, path (the
 * page) and params (the query) after connecting the element.
 */
export class PhxKiosk extends PhxElement {
  static properties = { project: {}, path: {}, params: { attribute: false }, now: { state: true }, idle: { state: true }, stamp: { state: true } };
  static styles = css`
    :host { display: block; min-height: 100vh; background: var(--bg); color: var(--fg); font-family: var(--font-body); }
    svg { display: inline-block; vertical-align: -3px; flex: none; }
    .page { zoom: var(--scale, 1.25); padding: 18px 28px 40px; max-width: none; }
    /* A whiteboard fills the screen itself: no zoom, no margins, no page scrolling. */
    :host(.fill) { height: 100dvh; overflow: hidden; }
    :host(.fill) .page { zoom: 1; padding: 0; }
    .bar { position: fixed; top: 10px; right: 12px; z-index: 30; display: flex; gap: 10px; align-items: center; font-size: 13px; color: var(--muted);
      background: color-mix(in srgb, var(--surface) 88%, transparent); border: 1px solid var(--line); border-radius: 999px; padding: 4px 6px 4px 12px;
      transition: opacity var(--dur, 200ms) ease; }
    .bar.idle { opacity: 0; pointer-events: none; }
    .bar b { font-variant-numeric: tabular-nums; color: var(--fg); font-size: 15px; }
    .bar a { display: inline-flex; padding: 4px 8px; border-radius: 999px; color: var(--muted); }
    .bar a:focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
    .error { color: var(--bad); padding: 24px; }
    :host(.hide-cursor) { cursor: none; }
    @media (prefers-reduced-motion: reduce) { .bar { transition: none; } }
  `;
  project = "";
  path = "";
  params?: URLSearchParams;
  now = new Date();
  idle = false;
  stamp = new Date();
  private view?: DocView;
  private fillWatch?: MutationObserver;
  private viewFor = "";
  private clock?: ReturnType<typeof setInterval>;
  private reloader?: ReturnType<typeof setInterval>;
  private idleTimer?: ReturnType<typeof setTimeout>;
  private liveTimer?: ReturnType<typeof setTimeout>;
  private stopLive?: () => void;
  private lock?: { release(): Promise<void> };
  private closeIcon?: unknown;
  private tCache?: [string, Translate];

  private get locale() {
    return this.sdk?.ui.locale() ?? "en";
  }

  private get t(): Translate {
    const loc = this.locale;
    if (this.tCache?.[0] !== loc) this.tCache = [loc, translator(loc)];
    return this.tCache[1];
  }

  connectedCallback() {
    super.connectedCallback();
    this.clock = setInterval(() => (this.now = new Date()), 15_000);
    // Changes in the project (pages, entries, cards …) show at once; bursts reload once.
    this.stopLive = this.sdk.live.onChange(() => {
      clearTimeout(this.liveTimer);
      this.liveTimer = setTimeout(() => this.refresh(), 800);
    });
    void this.keepAwake();
    document.addEventListener("visibilitychange", this.onVisible);
    window.addEventListener("pointermove", this.wake);
    window.addEventListener("pointerdown", this.wake);
    window.addEventListener("keydown", this.wake);
    this.wake();
    this.watchFill();
    this.startReload();
  }

  /** The view marks itself with "fill" when it fills the screen (a whiteboard). */
  private watchFill() {
    this.fillWatch?.disconnect();
    const view = this.view;
    if (!view) return;
    this.fillWatch = new MutationObserver(() => this.classList.toggle("fill", view.hasAttribute("fill")));
    this.fillWatch.observe(view, { attributes: true, attributeFilter: ["fill"] });
    this.classList.toggle("fill", view.hasAttribute("fill"));
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    clearInterval(this.clock);
    clearInterval(this.reloader);
    clearTimeout(this.idleTimer);
    clearTimeout(this.liveTimer);
    this.stopLive?.();
    this.fillWatch?.disconnect();
    void this.lock?.release().catch(() => {});
    this.lock = undefined;
    document.removeEventListener("visibilitychange", this.onVisible);
    window.removeEventListener("pointermove", this.wake);
    window.removeEventListener("pointerdown", this.wake);
    window.removeEventListener("keydown", this.wake);
  }

  // The host sets project, path and params after connecting the element.
  willUpdate(changed: Map<string, unknown>) {
    const page = this.page;
    if (page && page !== this.viewFor) {
      this.viewFor = page;
      this.view = this.sdk.ui.documentView(page, { kiosk: true });
      this.watchFill();
      this.stamp = new Date();
    }
    if (changed.has("params")) {
      const scale = scaleOf(this.params);
      if (scale) this.style.setProperty("--scale", String(scale));
      else this.style.removeProperty("--scale");
      this.startReload();
    }
  }

  /** Reloads the page every few minutes (?refresh=), in case a live update was lost. */
  private startReload() {
    clearInterval(this.reloader);
    this.reloader = setInterval(() => this.refresh(), refreshOf(this.params) * 60_000);
  }

  /** The page's slug: the first part of the path. */
  private get page() {
    return decodeURIComponent((this.path ?? "").split("/").filter(Boolean)[0] ?? "");
  }

  /** The screen stays on while the display is visible (Screen Wake Lock). */
  private async keepAwake() {
    try {
      const wl = (navigator as Navigator & { wakeLock?: WakeLock }).wakeLock;
      await this.lock?.release().catch(() => {});
      this.lock = await wl?.request("screen");
    } catch {
      /* not supported or not allowed: the display may dim */
    }
  }

  private onVisible = () => {
    if (document.visibilityState === "visible") {
      void this.keepAwake();
      this.refresh();
    }
  };

  /** Controls and the pointer disappear after a few seconds without input. */
  private wake = () => {
    this.idle = false;
    this.classList.remove("hide-cursor");
    clearTimeout(this.idleTimer);
    this.idleTimer = setTimeout(() => {
      this.idle = true;
      this.classList.add("hide-cursor");
    }, 4000);
  };

  private refresh() {
    void this.view?.reload().then(() => (this.stamp = new Date())).catch(() => {});
  }

  private leave(e: MouseEvent) {
    if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    this.sdk.ui.open(`d/${encodeURIComponent(this.page)}`);
  }

  render() {
    const t = this.t;
    if (!this.page) return html`<p class="error" role="alert">${t("kiosk.no_page")}</p>`;
    this.closeIcon ??= this.sdk.icons.render("x", 15);
    return html`
      <div class=${this.idle ? "bar idle" : "bar"} role="status">
        <b>${formatTime(this.now, this.locale)}</b><span>${t("kiosk.as_of", { date: formatDate(this.stamp, this.locale) })}</span>
        <a href="/p/${this.project}/d/${encodeURIComponent(this.page)}" title=${t("kiosk.leave")} aria-label=${t("kiosk.leave")} @click=${this.leave}>${this.closeIcon}</a>
      </div>
      <div class="page">${this.view ?? nothing}</div>`;
  }
}

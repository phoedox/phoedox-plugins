import { definePlugin } from "@phoedox/sdk";
import { PhxKiosk } from "./kiosk";

/**
 * The wall display as a plugin (ADR-0087, moved from the core): the screen
 * "kiosk" (/x/<project>/kiosk/<page>) and the document action "Open as wall
 * display" that opens it for a page.
 */
export default definePlugin({
  elements: { "phx-kiosk": PhxKiosk },
});

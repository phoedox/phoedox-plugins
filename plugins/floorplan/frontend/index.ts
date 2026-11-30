import { definePlugin } from "@phoedox/sdk";
import { FloorplanBlock } from "./block";
import { PhxFloorplan } from "./editor";

/**
 * Floor plans as a plugin (ADR-0087, moved from the core): the document type
 * "floorplan" (element phx-floorplan, edited in Phoedox's live draft) and the
 * ```floorplan block (phx-floorplan-block). The 3D view (three.js) is loaded
 * when someone opens it.
 */
export default definePlugin({
  elements: { "phx-floorplan": PhxFloorplan, "phx-floorplan-block": FloorplanBlock },
  blocks: [{ id: "floorplan", element: "phx-floorplan-block", icon: "land-plot" }],
});

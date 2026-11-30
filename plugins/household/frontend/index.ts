import { definePlugin } from "@phoedox/sdk";
import { PhxHousehold } from "./household";

/**
 * The Household tab as a plugin (ADR-0087, moved from the core): inventory,
 * warranties and power cost (backend tool household.overview), access links
 * for tradespeople, the printable emergency folder and the guest Wi-Fi card.
 */
export default definePlugin({
  elements: { "phx-household": PhxHousehold },
});

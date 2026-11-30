<img src="../../docs/branding/tiles/household.svg" width="64" height="64" alt="" align="right">

# Household

`com.phoedox.household` · version 1.0.0

![Inventory value, warranties and the yearly power cost of the household's appliances](screenshots/household.webp)

A **Household** tab for each project: what the household's things are worth, when their warranties end and what their power costs a year, temporary access to pages for tradespeople, a printable emergency folder and a guest Wi-Fi card.

## What it adds

- **Tab** "Household" (`/p/<project>/t/household`, element `<phx-household>`):
  - Tiles with the inventory value, the power use and cost per year and the warranties ending within 60 days.
  - The inventory: every entry with a price, purchase date, warranty or power field (core kinds `appliance` and `device`, or own fields of other kinds) with its warranty (days left, expired) and its yearly kWh and cost, the most expensive to run first. Names link to the entries.
  - **Access for tradespeople** (editors and owners): read-only links to the chosen pages that expire after 1–30 days, as with Share. Floor plans are preselected.
  - **Emergency and handover folder**: the chosen pages (emergency contacts, shut-off valves, fuses …; pages whose title or category mentions emergency or handover are preselected) as one printable document, plus the link to the project's emergency copy (HTML).
  - **Guest Wi-Fi**: a printable card with a QR code that phone cameras understand. The password is not stored.
- **Setting** "Electricity price (€/kWh)" per project, default 0.35.
- **Tool** `household.overview` for AI clients: the same overview as JSON (items with slug, name, kind, price, purchaseDate, warrantyUntil, warrantyDays, power, standby, hours, kwh, cost; totals value, kwh, cost, pricePerKwh, expiring).
- **Warranty reminders**: once a day the plugin looks for warranties that end within 30 days. The person responsible for the entry (else the project owners) gets one notice per entry and warranty date, in Phoedox and by mail as they chose.

## Fields

| Field | Meaning |
|---|---|
| `price` | Purchase price (€); the sum is the inventory value |
| `purchase_date` | Purchase date (YYYY-MM-DD) |
| `warranty_until` | Last day of the warranty (YYYY-MM-DD) |
| `power` | Watts while in use (for smart plugs it is what they measure, so it is not counted) |
| `standby` | Watts the rest of the day |
| `hours_per_day` | Hours in use per day; without it a device with power and no standby runs all day (fridge, router) |

Yearly kWh = (power × hours + standby × (24 − hours)) × 365 / 1000; the cost uses the project's electricity price. Attach receipts and warranty cards to the entry as files.

This tab used to be built into Phoedox. Phoedox installs and enables this plugin where the household tab was used, or shows which plugin the tab needs.

## Setup

1. A system administrator installs the plugin under **Administration → Plugins** (from the store, or the `.phxp` package).
2. A project owner enables it under **Project settings → Agents, plugins & webhooks → Plugins** and sets the electricity price there.

## Permissions

- `graph:read` – reads the entries with their price, warranty and power fields for the overview and the reminders.
- `notify:send` – sends the warranty reminders to the person responsible for an entry or the project owners.

Access links, the folder's pages and the QR code of the Wi-Fi card use the signed-in person's own rights in the browser.

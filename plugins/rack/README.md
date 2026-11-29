<img src="../../docs/branding/tiles/rack.svg" width="64" height="64" alt="" align="right">

# Rack

`com.phoedox.rack` · version 1.0.0

![A rack with its devices by height unit, each with its live status](screenshots/rack.webp)

A ```rack block for pages and whiteboards: a 19" rack entry with the devices mounted in it by height unit, each with its live status and a link to its entry. Overlapping devices and devices without a position are shown.

## What it adds

- **Block** ```` ```rack ```` for pages and whiteboards, interactive in the web app through `<phx-rack>` (it looks again every minute while the page is visible).
- **Tool** `rack.layout` for AI clients: the units, devices, status, unplaced devices and overlaps of a rack.

## Example

`````markdown
```rack
@rack-basement
```
`````

Devices appear by their relation `mounted_in` to the rack with the attributes `u` (lowest height unit, 1 = bottom) and `height` (units, default 1). The rack's attribute `height_units` sets its size (default 42). A `title:` line replaces the rack's name.

Publications and shared single pages show only the rack's name: entries stay inside the project.

This block used to be built into Phoedox. Pages and whiteboards that already use it keep working: Phoedox installs and enables this plugin where the block is used, or shows which plugin the block needs.

## Setup

1. A system administrator installs the plugin under **Administration → Plugins** (from the store, or the `.phxp` package).
2. A project owner enables it under **Project settings → Plugins**.

## Permissions

- `graph:read` – reads the rack, the devices mounted in it and their live status.

<img src="../../docs/branding/tiles/floorplan.svg" width="64" height="64" alt="" align="right">

# Floor plan

`com.phoedox.floorplan` · version 1.0.0

![A floor plan with rooms, walls, doors, windows, cables and devices with their live status](screenshots/plan.webp)

Floor plans as documents: rooms, walls with doors and windows, devices, cables, photos and Wi-Fi measurements of one floor, all in millimetres. Several people draw at once in a shared draft and publish it; plans are imported from a picture, a PDF or another floor plan tool (DXF, IFC, RoomPlan) and shown in 3D across floors.

## What it adds

- **Document type** `floorplan` (New → Floor plan), drawn by `<phx-floorplan>`: tools for walls, doors and windows, rooms, devices, photos, cables, Wi-Fi measurements (with a speed test and a heat map) and calibrating a background; a 2D/3D switch. Editing runs in the shared draft (live with several people, undo, review, publish).
- **Graph in step:** after each save the plugin links devices `located_in` the room they stand in, rooms `part_of` the plan's floor (and fills their area), network cables `wired_to` and power cables `powered_by` their ends. It removes only edges it drew itself.
- **Block** ```` ```floorplan ```` for pages and whiteboards: a plan or one room of it with the live status of its devices (`<phx-floorplan-block>`).
- **Pictures** for publications, the offline copy and printing (`doc_render`): background, rooms, walls, cables and devices; publications show devices without names.
- **Tools** for AI clients: `floorplan.save` (create or replace a plan; Phoedox also offers it as `save_floorplan`) and `floorplan.get` (rooms with area and devices).

## Example

`````markdown
```floorplan
plan: ground-floor
room: Kitchen
```
`````

`devices: no` hides the devices, `title:` replaces the heading.

Floor plans used to be built into Phoedox. Existing plans keep their content: Phoedox installs and enables this plugin where floor plans exist, or shows which plugin they need.

## Setup

1. A system administrator installs the plugin under **Administration → Plugins** (from the store, or the `.phxp` package).
2. A project owner enables it under **Project settings → Plugins**.

## Permissions

- `graph:read` – reads entries for names, live status, the 3D view and the sync.
- `graph:write:room` – fills the area of room entries.
- `graph:link` – links devices to rooms, rooms to floors and cable ends to each other, without changing the entries themselves.
- `docs:read` – reads floor plans for the block, the 3D view of all floors and pictures.
- `docs:write:floorplan` – `floorplan.save` writes floor plans (with the caller's rights).

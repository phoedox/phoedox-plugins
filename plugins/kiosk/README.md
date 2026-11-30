<img src="../../docs/branding/tiles/kiosk.svg" width="64" height="64" alt="" align="right">

# Wall display

`com.phoedox.kiosk` · version 1.0.0

![A page as a wall display with the clock bar, updating itself](screenshots/kiosk.webp)

Shows one page full screen without the app around it – a family board on a tablet in the hallway, a status page on a TV in the office, a whiteboard on a meeting room screen.

## What it adds

- **Document action** "Open as wall display" on every page, decision, board, calendar and whiteboard: opens it full screen in a new tab.
- **Screen** "Wall display" (`/x/<project>/kiosk/<page>`, element `<phx-kiosk>`):
  - The page as Phoedox shows it, without editing; a whiteboard fills the whole screen.
  - Updates live when something in the project changes and reloads every 10 minutes in case the connection was lost.
  - Keeps the screen awake (Screen Wake Lock, where the browser allows it).
  - A small bar with the clock, the time of the last update and a button to leave; it and the pointer hide after a few seconds without input.

## Options

Add them to the address:

| Option | Meaning |
|---|---|
| `?scale=1.4` | Text size (0.5–3, default 1.25) |
| `?refresh=15` | Reload every so many minutes (1–240, default 10) |

Example: `https://phoedox.example.org/x/home/kiosk/family-board?scale=1.5&refresh=30`

The display shows what the signed-in person may read. For a device in a shared place, sign in there with an account that may only read the project.

This view used to be built into Phoedox (`/kiosk/<project>/<page>`). Phoedox installs and enables this plugin where it is needed, or shows which plugin the view needs.

## Setup

1. A system administrator installs the plugin under **Administration → Plugins** (from the store, or the `.phxp` package).
2. A project owner enables it under **Project settings → Agents, plugins & webhooks → Plugins**.

## Permissions

None: the plugin has no backend and shows pages with the signed-in person's own rights.

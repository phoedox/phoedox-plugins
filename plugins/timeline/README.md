<img src="../../docs/branding/tiles/timeline.svg" width="64" height="64" alt="" align="right">

# Timeline

`com.phoedox.timeline` · version 1.1.0

![A vertical timeline grouped by year, with ranges, colours and descriptions](screenshots/timeline.webp)

A ```timeline block for pages and whiteboards: dated events, one per line, with an optional end date or "– today", a colour and indented description lines. Shown as a vertical list grouped by year or month, or on a horizontal time axis. Titles and descriptions keep Markdown, @entry mentions and [[page]] links.

## What it adds

- **Block** ```` ```timeline ```` for pages and whiteboards, shown in the web app through `<phx-timeline>`
  (vertical list as HTML with links; horizontal axis and every other place as SVG from the backend).

## Format

- Option lines at the top (all optional): `title: …`, `layout: vertical | horizontal`,
  `group: year | month | none` (vertical list, default `year`), `order: oldest | newest`.
- One event per line: a date, optionally an end date, then the title.
  - Dates: `2024`, `2024-05`, `2024-05-17`, `17.5.2024`, `5.2024`.
  - Ranges: `2021-03 – 2021-06`, `2021-03 - 2021-06`, `2021..2023`, `2022-09 – today` (also `heute`).
  - A colour at the end: `[blue]`, `[green]`, `[orange]`, `[purple]`, `[pink]`, `[red]`, `[yellow]`, `[gray]`.
- Indented lines below an event are its description (Markdown, `@entry`, `[[page]]`).
- **Dates from the knowledge graph** (ADR-0105), as option lines at the top:
  - `from: contract` – every date attribute of the entries of that kind;
  - `from: device.warranty_until` – exactly that attribute;
  - `from: contract.start .. contract.end` – one range per entry from two attributes;
  - several sources separated by commas or in several `from:` lines; a colour after a source
    (`contract.cancel_by [red]`) applies to its events; `only: future` or `only: past` limits the graph's events.
  - Events are titled "<entry> – <attribute>" and link to the entry; an attribute counts as a date
    when its value is an ISO date (`2024-05-17`, `2024-05`). Manual lines can follow.
- Empty lines and lines starting with `#` are skipped. At most 300 events.

## Example

`````markdown
```timeline
title: Our house
2019-05 Moved in
  Two rooms, a garden and a small basement.
2021-03 – 2021-06 Garage converted [green]
  The homelab got its own room and circuit.
2024-04 Solar panels on the roof [yellow]
```
`````

`````markdown
```timeline
title: What is due
only: future
from: contract.cancel_by [red], device.warranty_until
from: contract.start .. contract.end [purple]
```
`````

## Permissions

- `graph:read` – to read the dates of the entries named in `from:` lines.

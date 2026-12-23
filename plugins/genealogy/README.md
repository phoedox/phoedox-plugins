<img src="../../docs/branding/tiles/genealogy.svg" width="64" height="64" alt="" align="right">

# Family tree

`com.phoedox.genealogy` · version 0.3.8

A family tree in the project's knowledge graph, with help for AI clients to fill it from
questions, uploaded documents, GEDCOM files and their own research.

![Ancestors of a person in a family tree block](screenshots/tree.webp)

![A relative's page with family, places and sources](screenshots/person.webp)

## What it adds

- **Kinds** (labels in English and German; projects add own fields under *Kinds & fields*):
  - `relative` – given names, call name, surname, birth name, further surnames (one per
    marriage, name changes, adoption: `Huber (married to @josef-huber, 1921–1934); Weber
    (name change, from 1950)`; the entry page lists them as “Names”, search finds every
    one, GEDCOM keeps them as further `NAME` records), other names and spellings,
    sex, birth, baptism with godparents, denomination, occupations, death with cause,
    burial, grave, living, notes. Dates may be exact or approximate (`about 1850`,
    `before 1900`, `between 1850 and 1855`; German and GEDCOM forms are understood).
  - `place` – today's name and district, the names, district and state **at the time**,
    country, coordinates, GOV id.
  - `parish` – denomination, deanery or diocese, where its registers are kept today.
  - `source` – church book, civil record, certificate, family book, Ahnenpass, gravestone,
    letter, photo, oral, website, GEDCOM; scans are files attached to the entry.
- **Relations**: `child_of`, `partner_of` (wedding date, place and parish, divorce),
  `sibling_of` (when the parents are unknown, and for half, step and foster siblings:
  `type` on the relation, `siblings: [{a, b, type}]` in `add_family`), `born_in`, `baptized_in`, `died_in`,
  `buried_in`, `lived_in` (with the spelling of the record), `parishioner_of`, `parish_in`
  and `documented_by` (which facts, page, certainty).
- **Block** ```` ```familytree ```` for pages and whiteboards (ADR-0114): the family of a
  person (ancestors above, children below, siblings with their families beside), only the
  ancestors or only the descendants. Single branches open and close with the small
  handles on each person (parents on top, siblings at the side, children below), and the
  block can keep chosen branches open (`open:`) or closed (`closed:`); "Expand all" opens
  every branch within the chosen generations – siblings, and parents and children only as
  far up and down as the generations reach (again: back to the default). The father's relatives open to the left, the
  mother's to the right, so no other family stands between a couple; when
  older generations push a couple apart, their children hang from a line joining both. In the web app the
  tree is a canvas: drag to move, Ctrl + wheel or pinch to zoom, fit to screen, full
  screen, an overview map (in the page's enlarged view the tree fills the dialog); the person clicked keeps their place while the tree
  rearranges. A path of the people visited goes back, "Find person …" searches the whole
  tree, a side panel shows a person's family with "Show their tree" and "Open entry", the
  arrow keys walk the family, and "Copy block" copies the current view as block text.
  The printer button prints the tree as it is open on one sheet, A4 to A0 (a poster on A1):
  choose dates (none, years, full dates), places, birth names, occupations, weddings, the
  colour bar and a title; a page preview shows how large the names come out and warns when
  they get too small. For wide trees the reader chooses how the generations run – down the
  sheet as on screen, or from left to right (people one below the other, which roughly
  doubles the size of the names) – and whether to print one poster or two, one per parent's
  side (the person, their siblings and children are on both). Print, save as PDF for a print
  shop, or download an SVG (one file per poster).
  (`genealogy.chart` with `details: true` adds the full dates, places, occupations and
  weddings.)
  The view **Map** (`view: map`) is the origin map: every ancestor stands at their birth place
  (else baptism, residence or death place), lines run from the parents' places to the
  child's, coloured by the family line of a grandparent (or parent, great-grandparent:
  "Colours by"), so it shows where the families came from and where they met. A click on
  a place lists the people from there; "Show their origins" moves the map to one of them.
  Places still without coordinates can be looked up in OpenStreetMap with one button
  (only the place names are sent, one per second; the coordinates are stored on the place
  with where they came from). By default the map is drawn by the plugin itself from
  Natural Earth borders of today, without map tiles from other servers, so it works
  offline. "Background" switches to **OpenStreetMap** or **OpenTopoMap** (relief): only
  after the reader agrees, because their browser then loads tiles from
  tile.openstreetmap.org or opentopomap.org and sends its IP address there; the choice
  and the consent are remembered in this browser. The map prints like the tree (A4 to
  A0, its own title), with the tiles drawn in at about 120 dpi; "Download SVG" embeds
  them, so the file opens without the network.
  Partners are joined by a solid line, a divorced couple (`divorce_date`) by a dashed one.
  Adopted, foster and step children (parent relation `type`) get a dashed, dotted or
  dash-dotted line to their parents and a marker on their box; GEDCOM import and export
  keep them (`PEDI`, `_FREL`/`_MREL`). With more than two parents, the parents by birth
  stand above the person and a step or adoptive parent stands beside their partner with
  a line of their own.
  Published pages, PDFs and readers outside the project get the same layout as a picture.
- **Entry view** for relatives: life events with places and parish, parents, partners,
  children, siblings (half, step and foster siblings marked), sources, what is still open and the
  navigable family tree.
- **Page type** "Family tree" in New → Page: asks for the person and creates a page with the
  family tree block.
- **Import** (New → Import): "Family tree (GEDCOM)" for `.ged` files and "Family tree (JSON)"
  for JSON files in the format below; a preview shows what would change before anything is
  saved, and people already in the tree are completed, not doubled.
- **Command**: export a GEDCOM file (command palette).
- **Settings** per project: how living people appear outside the project (publications,
  shared pages, guests) and in GEDCOM exports – as "living person" without data (default),
  left out, or shown – and after how many years without a death date someone counts as
  deceased (110).

## Example

`````markdown
```familytree
@lena-mueller-1985
view: family
generations: 4
open: @georg-schmidt-1890 siblings, @karl-mueller-1950 children
closed: @peter-mueller-1952 parents
title: Lena's family
```
`````

- `view`: `family` (ancestors above, children and grandchildren below, siblings with their
  partners and children beside), `ancestors`, `descendants` (children and grandchildren
  with their partners) or `map` (the origin map of the ancestors; German `karte`,
  `herkunft`). Without `view` a block shows the ancestors.
- `generations` (1–8, default 4) counts the rows from the person upwards (ancestors and
  family) or downwards (descendants); the family view shows at most two rows of children.
- `open` and `closed` list branches as `@person parents`, `@person siblings` or
  `@person children`; `@person` alone means all three.
- German keys work too (`ansicht: familie`, `generationen: 3`, `offen: @x geschwister`,
  `zu: @y eltern`, `titel: …`).

## JSON format

The JSON import reads the same format as the tool `genealogy.add_family`: an object with
`people`, `parents`, `partners`, `siblings` and `sources`, or just an array of people. Each
person has a `ref` that the other lists use; dates may be exact (`1921-03-12`, `12.03.1921`) or
vague (`about 1850`, `before 1900`); places name today's place and its district.

```json
{
  "sources": [{ "ref": "fb", "title": "Family book Müller", "source_type": "family_book" }],
  "people": [
    { "ref": "anna", "given_names": "Anna Maria", "surname": "Müller", "birth_name": "Schmidt", "sex": "female",
      "surnames": [{ "name": "Weber", "kind": "married", "partner": "@georg-weber-1915", "to": "1944" }],
      "birth": { "date": "12.03.1921", "place": { "name": "Kirchheim unter Teck", "district": "Landkreis Esslingen" } },
      "death": { "date": "2003-11-02" },
      "sources": [{ "source": "fb", "facts": "birth", "page": "3" }] },
    { "ref": "karl", "given_names": "Karl", "surname": "Müller", "sex": "male", "birth": { "date": "about 1918" } },
    { "ref": "peter", "given_names": "Peter", "surname": "Müller", "sex": "male", "birth": { "date": "1950" } }
  ],
  "parents": [{ "child": "peter", "parent": "anna" }, { "child": "peter", "parent": "karl" }],
  "partners": [{ "a": "anna", "b": "karl", "type": "marriage", "wedding_date": "1949-06-18" }]
}
```

All fields are described in `schemas/add-input.json`. A JSON file in another format can be
given to an AI client instead: it reads it and writes it with `genealogy.add_family`.

## AI clients

| Tool | What it does |
| --- | --- |
| `genealogy.guide` | How the tree is kept and the order of work: ask, read documents, research, write |
| `genealogy.gaps` | Missing parents, dates, places, parishes, weddings; facts without a source; contradictions; possible duplicates – closest relatives first, each with a hint where to look |
| `genealogy.person` | Everything about one relative (Markdown, or JSON for the entry view) |
| `genealogy.tree` | Ancestors or descendants as an outline |
| `genealogy.chart` | The laid-out chart (boxes, handles and links) for the web app: view family, ancestors or descendants, with `open` and `closed` branches |
| `genealogy.map` | The origin map of a relative: ancestors at their places, parent → child links, the family lines (`lines` 1–3) and the places still without coordinates |
| `genealogy.geocode` | Look one place up in OpenStreetMap (Nominatim) and store `lat`/`lon` with the source; one place per call, at most one per second |
| `genealogy.find` | Relatives by words of the name, birth name, further surnames, a year or a place (Müller = Mueller) |
| `genealogy.add_family` | Add or complete people, parents, partners, siblings and sources in one call; finds existing people, fills empty fields, replaces approximate dates with exact ones that fit, reports differences |
| `genealogy.import_gedcom` | Import a GEDCOM 5.5.1 or 7 file; people already in the tree are completed, not doubled (`dry_run` counts first) |
| `genealogy.import_json` | Import a JSON file in the add_family format (the import dialog uses it) |
| `genealogy.export_gedcom` | The tree as GEDCOM 5.5.1, living people following the setting |

Online research is done by the AI client with its own web tools (GOV for places, Matricula,
Archion, FamilySearch, local family books). The guide asks it to record what it finds as a
source with a certainty and never to search for living people.

## Setup

1. A system administrator installs the plugin under **Administration → Plugins** (from the store, or the `.phxp` package).
2. A project owner enables it under **Project settings → Plugins** and may change the settings there.

## Permissions

- `graph:read` – reads the family to draw it and to answer the tools.
- `graph:write:relative,place,parish,source` – writes only its own kinds, when a person or an AI client adds family members or imports a GEDCOM or JSON file. In projects that review AI changes, AI writes become suggestions.

- `net:fetch:nominatim.openstreetmap.org` – only for "Look up in OpenStreetMap" and
  `genealogy.geocode`: sends a place's name, district, state and country (never people)
  to OpenStreetMap's Nominatim, one request per second at most, with a plugin User-Agent.
  Places that already have coordinates are not looked up.

No secrets.

The country borders of the map come from [Natural Earth](https://www.naturalearthdata.com/)
(public domain) via world-atlas, simplified and built into the plugin
(`tools/basemap.ts` regenerates `frontend/basemap-data.ts`). Place coordinates found
online are © OpenStreetMap contributors (ODbL); the source is stored on the place.
Map tiles: © OpenStreetMap contributors (ODbL), served by the OpenStreetMap Foundation
under its tile usage policy; OpenTopoMap © OpenStreetMap contributors, SRTM, map style ©
OpenTopoMap (CC-BY-SA). The attribution is shown on the map and printed on the sheet.

## Development

```bash
go test ./plugins/genealogy/...
```

```bash
scripts/pack.sh genealogy
```

The package lands in `dist/com.phoedox.genealogy-0.1.0.phxp`. See the repository README for the layout of a plugin.

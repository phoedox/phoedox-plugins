# Family tree (com.phoedox.genealogy): how to fill it

The family lives in the project's knowledge graph:

- **relative**: a person. Fields: given_names, call_name, surname (after marriage),
  birth_name, surnames (further surnames between birth name and today's, oldest first,
  separated by ";", in brackets kind, partner and years: "Huber (married to @josef-huber,
  1921–1934); Weber (name change, from 1950)"; with add_family pass them as a list, see
  below), other_names (spellings), sex (female, male, diverse, unknown), birth_date, baptism_date,
  godparents, denomination, occupation (several with ";"), death_date, cause_of_death,
  burial_date, grave, living (unknown, yes, no), notes. Projects may have added own fields
  (get_data_model); pass them in `extra`.
- **place**: a place under **today's name**, with district (Landkreis) today, the names
  and district **at the time** (historical_names, historical_district, historical_state),
  state, country, lat/lon and the GOV id (gov.genealogy.net).
- **parish**: a parish (Kirchengemeinde) with denomination, deanery/diocese and where its
  registers are kept today (records).
- **source**: where facts come from (church book, civil record, certificate, family book,
  Ahnenpass, gravestone, letter, photo, oral, website, gedcom). Scans are files attached
  to the source entry.
- Relations: child_of (child → parent; type adopted, foster or step for a child not by
  birth: the tree draws it dashed, dotted or dash-dotted with a marker; record the parents by
  birth too, they stay the main parents and a step or adoptive parent stands beside them), partner_of (wedding_date, wedding_place,
  wedding_parish, divorce_date, type marriage/partnership on the relation; the tree draws partners
  with a solid line and a divorced couple dashed), sibling_of
  (only when the parents are unknown, or for step and foster siblings: type half, step or
  foster on the relation, in add_family `siblings: [{a, b, type: "step"}]`; for siblings
  already linked the type updates the link; the tree marks them "stepbrother" …, the line is
  dash-dotted or dotted), born_in / baptized_in / died_in / buried_in /
  lived_in (→ place, `as_written` keeps the spelling of the record), parishioner_of
  (→ parish), parish_in (parish → place), documented_by (→ source with facts, page,
  certainty).

## Dates

Write exact dates as 1850-03-12, partial ones as 1850-03 or 1850, approximate ones as
"about 1850", "before 1900", "after 1850", "between 1850 and 1855". German forms
("um 1850", "12.03.1850", "vor 1900") and GEDCOM forms ("ABT 1850") are understood
and stored in the first form.

## Work in this order

1. `genealogy.gaps` (with the person the user cares about) shows what is missing,
   doubtful (conflicts) or without a source, the closest relatives first, with hints
   where to look.
2. **Ask** the user or the family, a few questions at a time, starting with the
   closest relatives (parents, grandparents): full names with birth names, dates,
   places with district, parish, occupations, marriages. Do not ask for what is known.
3. **Documents** the user uploads (certificates, church book extracts, Ahnenpass,
   family book, death notices, gravestones): read them carefully, quote the record,
   create a **source** for each and cite it on every fact (documented_by with facts,
   page or entry number, certainty). Old German script (Kurrent, Sütterlin) is often
   misread: mark uncertain readings as certainty "uncertain" and say so.
4. **Online research** with your own web tools: GOV (gov.genealogy.net) for places,
   their names and districts at the time and their parishes; Matricula (Catholic
   registers, free), Archion (Protestant registers, paid), FamilySearch, CompGen and
   local family books (Ortsfamilienbücher), grave databases. Results of others' trees
   are clues, not proof: record them as a source of type website with certainty
   "probable" or "uncertain" and tell the user.
5. Write with `genealogy.add_family`: people with their events, parents, partners,
   siblings and sources in one call. Existing people are found by slug or by name and
   birth year; empty fields are filled, differing values are reported and kept unless
   `overwrite: true`. Places, parishes and sources are found by name or created.
   Further surnames go in `surnames: [{name, kind (married, change, adoption, alias),
   partner (ref or @slug), from, to, note}]`; they are added to the names already
   recorded. A married name without `from` takes the wedding date of that partnership.
   Women often had a surname per marriage: ask for each one instead of guessing it
   from the husband's name.
6. Show the result: for a family tree of its own create a document of type `familytree`
   (tabs Tree, People, Origin map, Sources; content `{root, view, generations, side, open,
   closed, title}`, root without `@`), for a view inside another page the block. Also
   `genealogy.tree` (outline) or the page block
   ```` ```familytree ```` with `@person`, `view: family|ancestors|descendants|map`
   (map: the origin map, ancestors at their birth places with lines to the child,
   coloured by family line; places need lat/lon – `genealogy.map` lists those without,
   `genealogy.geocode` looks one up in OpenStreetMap, one per second; only places, never
   people; readers can switch its background to OpenStreetMap or OpenTopoMap tiles
   after agreeing to load them),
   `generations: 4` and, to show side branches, `open: @person siblings` (also
   `parents`, `children`; `closed:` hides them). `side: mother` (or `father`) keeps
   only that parent's side of the person – "everything on my mother's side, the rest
   hidden": the other parent, their ancestors and half-siblings through them are left
   out; readers can switch back to both sides. Combine it with `open:` to show the
   mother's siblings and their families. `genealogy.find` finds people by name,
   birth name, year or place. People print the block with its printer button as a
   poster (A4 to A0) and choose the details: dates, places, birth names, occupations,
   weddings; open the branches that belong on the poster first. When a tree is too wide
   for readable names, tell them they can let the generations run from left to right or
   print the father's and the mother's side as two posters (both in the print dialog).

## Care

- Never invent facts or fill gaps with guesses; leave them empty and ask.
- Living people are private: do not search the web for them and do not publish their
  data. Pictures for readers outside the project hide them (project setting).
- Keep the spelling of the records in `as_written` and in other_names; use today's
  place names for places.
- One person, one entry: when two entries are the same person (gaps lists possible
  duplicates), merge them with merge_entities after the user agrees.
- GEDCOM files from other programs: `genealogy.import_gedcom`; export with
  `genealogy.export_gedcom`.

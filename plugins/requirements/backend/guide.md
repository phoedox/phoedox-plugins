# Requirements catalog (com.phoedox.requirements)

Requirements are entries of kind `requirement` (attributes `number`, `text`, `level`
must/should/may, `source`, `location`, `category`, `status`), each linked
`requirement_of` its `regulation`. Anything that fulfils a requirement links to it with
`satisfies` (for example a `process_step` of an imported process, a service or a page's
entry) – set such links with `link_entities` when a person confirms them.

**Getting requirements in**
- A table (CSV, Excel): `requirements.import_table` – columns are recognised by their
  names (Nr./ID, Titel, Anforderung/Text, Verbindlichkeit/Priorität, Quelle, Kapitel …);
  name them with `columns` otherwise. Try `dry_run` first.
- A regulation as PDF/Word in Phoedox: people use New → Import → "Regulation"; the
  project's AI reads it (background AI budget), without AI it is read by rules.
- A document you can read yourself (an uploaded PDF, a pasted text, a web page): read it
  and send the requirements with `requirements.add` – one per obligation, numbers and
  wording exactly as in the source, `location` with clause and page. Show the user a
  preview (`dry_run`) for long lists.

A second import of the same source updates the same entries (slugs come from the source
and the number). Never invent requirements or numbers; when a clause is unclear, ask.

**Coverage**
- `requirements.coverage` with a regulation or a process: satisfied, open (must first),
  changed since linked, and steps without a requirement. Use it before saying a process
  is complete or compliant.
- `requirements.suggest_links` (process, optionally regulation): the project's AI proposes
  steps that satisfy requirements. Show the proposals with their reasons, ask, then call it
  again with `apply: true` (or link single ones with `link_entities`).
- `requirements.report` writes the coverage as a page that people print as PDF.
- A ```coverage block (`@regulation` or `@process`, optionally `level: must`) shows the
  same table on a page or whiteboard.
- When a re-import changes the wording of a requirement that something satisfies, its
  status becomes `changed` with `previous_text`: check the links, then set status
  `confirmed` with `upsert_entity`.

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

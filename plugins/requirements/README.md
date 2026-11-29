<img src="../../docs/branding/tiles/requirements.svg" width="64" height="64" alt="" align="right">

# Requirements catalog

`com.phoedox.requirements` · version 0.2.0

![A regulation with the requirements imported from its catalog](screenshots/import.webp)

Requirements from regulations, standards, contracts and specifications as entries of the knowledge graph. They come from tables, from documents the project's AI reads, or from AI clients. Each requirement keeps its number, its wording, its level (must, should or may), its source and where it stands in the source. Processes, services and other entries link to the requirements they satisfy. This is part of "From process model to code" (ADR-0094): the requirements become acceptance criteria for prototypes and implementations.

## What it adds

- **Kinds** `requirement` (attributes `number`, `text`, `level`, `source`, `location`, `category`, `status`) and `regulation`.
- **Relations** `requirement_of` (requirement → regulation) and `satisfies` (any entry → requirement). The plugin may create `satisfies` links from other entries to its requirements.
- **Two entries in the import dialog** (New → Import), both with a preview before anything is saved:
  - **Requirements (CSV, Excel).** One requirement per row, from `.csv` (comma, semicolon or tab, also Excel's Windows encoding) or `.xlsx`. Columns are recognised by their names in English and German, e.g. Nr./ID, Titel, Anforderung/Text, Verbindlichkeit/Priorität (Muss/Soll/Kann, MoSCoW, high/medium/low), Quelle, Kapitel/Fundstelle and Kategorie.
  - **Regulation (PDF, Word).**
    - The project's AI reads a `.pdf`, `.docx` or `.odt` file and creates one requirement per obligation. Each keeps its number and its place (clause and page), and its level comes from the wording.
    - This uses the background AI budget of the project.
    - The preview's answer is kept, so the import itself does not ask the AI again.
    - Without AI, numbered clauses with an obligation are taken by rules: muss, hat … zu, shall, must, soll, should … Paragraphs (1), (2) are counted under their §.
- **Tools** for AI clients:
  - `requirements.import_table` (`columns` names columns that are not recognised);
  - `requirements.import_document`;
  - `requirements.add` for requirements the AI read itself, from an uploaded PDF, a web page or a pasted text;
  - `requirements.guide`.

A second import of the same source updates the same entries. Slugs come from the source and the number.

## Coverage

- **```coverage block** for pages and whiteboards: what is satisfied, open or changed, with a bar on top. Write `@regulation` or `@process`, optionally with `level: must`.
- **`requirements.coverage`** gives the same report as Markdown, CSV or JSON. For a process it also lists the steps without a requirement.
- **`requirements.suggest_links`**: the project's AI proposes which steps of a process satisfy which requirements, each with a short reason. People confirm; with `apply` the `satisfies` links are made.
- **`requirements.report`** writes the coverage as a page in the *Requirements* folder and updates it on the next call. Print it as PDF for audits.
- **Changed wording.** When a re-import changes a requirement that something satisfies, the requirement gets status `changed` and keeps `previous_text`, so the links can be checked.

## Setup

1. A system administrator installs the plugin under **Administration → Plugins**.
2. A project owner enables it under **Project settings → Plugins**.
3. For reading PDF/Word files with AI, the project needs AI for background jobs (instance AI, the organization's setting and a monthly budget). PDFs are read best when the server has `pdftotext` (the `full` image); otherwise a built-in reader handles PDFs with a text layer.

## Permissions

- `graph:read`: reads existing requirements.
- `graph:write:requirement,regulation`: creates and updates only these two kinds.
- `docs:write:markdown`: writes the coverage report page.
- `ai:use`: asks the project's AI to read regulations and to propose links. This counts against the project's monthly AI budget.

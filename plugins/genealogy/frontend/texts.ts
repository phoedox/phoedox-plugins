import type { PhoedoxSdk } from "@phoedox/sdk";

/** Texts of the plugin in German and English. */
export const texts = {
  en: {
    family: "Family", ancestors: "Ancestors", descendants: "Descendants", generations: "Generations", view: "View",
    center: "Show their tree", open: "Open entry",
    living: "Probably living – hidden outside the project", birth: "Birth", baptism: "Baptism", parish: "Parish", occupation: "Occupation",
    residence: "Lived in", death: "Death", burial: "Burial", parents: "Parents", partners: "Partners", children: "Children", siblings: "Siblings",
    half: "half", half_sibling: "Half sibling", sources: "Sources", open_points: "Still open", nothing: "Nothing recorded yet.", none_open: "Nothing open – well documented.",
    exportGed: "Family tree: export GEDCOM file",
    exported: "GEDCOM file saved.", failed: "That did not work.",
    certain: "certain", probable: "probable", uncertain: "uncertain",
    find: "Find person …", nobody: "Nobody found", shown: "shown",
    back: "Back", home: "Back to {name}", path: "Path",
    show_parents: "Show parents", hide_parents: "Hide parents", show_siblings: "Show {n} siblings", hide_siblings: "Hide siblings",
    show_children: "Show {n} children", hide_children: "Hide children", show_tree: "Show {name}'s ancestors",
    zoom_in: "Zoom in", zoom_out: "Zoom out", fit: "Fit to screen", focus: "Back to the centre person", full: "Full screen", exit_full: "Exit full screen",
    overview: "Overview – click to move", close: "Close",
    rel_child: { adopted: "adopted", foster: "foster", step: "stepchild" }, rel_parent: { adopted: "adoptive parent", foster: "foster parent", step: "step parent" },
    rel_title: { adopted: "Adopted child of the parents above", foster: "Foster child of the parents above", step: "Stepchild of the parents above" },
    expand_all: "Expand all", collapse_all: "Collapse all", expand_failed: "Could not open all branches.",
    too_many: "Very large tree: stopped at {n} people.",
    copy: "Copy block", copied: "Block with this view copied – paste it into a page.", copy_failed: "Copying is not allowed here.",
    hint: "Drag to move · Ctrl + wheel or pinch to zoom · Double-click a person to centre them",
    hint_full: "Drag or scroll to move · Ctrl + wheel or pinch to zoom · Double-click a person to centre them",
    tree: "Family tree", loading: "Loading …",
  },
  de: {
    family: "Familie", ancestors: "Vorfahren", descendants: "Nachkommen", generations: "Generationen", view: "Ansicht",
    center: "Ihren Stammbaum zeigen", open: "Eintrag öffnen",
    living: "Lebt vermutlich – außerhalb des Projekts verborgen", birth: "Geburt", baptism: "Taufe", parish: "Kirchengemeinde", occupation: "Beruf",
    residence: "Wohnort", death: "Tod", burial: "Beerdigung", parents: "Eltern", partners: "Partner", children: "Kinder", siblings: "Geschwister",
    half: "halb", half_sibling: "Halbgeschwister", sources: "Quellen", open_points: "Noch offen", nothing: "Noch nichts erfasst.", none_open: "Nichts offen – gut belegt.",
    exportGed: "Stammbaum: GEDCOM-Datei exportieren",
    exported: "GEDCOM-Datei gespeichert.", failed: "Das hat nicht geklappt.",
    certain: "sicher", probable: "wahrscheinlich", uncertain: "unsicher",
    find: "Person suchen …", nobody: "Niemand gefunden", shown: "sichtbar",
    back: "Zurück", home: "Zurück zu {name}", path: "Pfad",
    show_parents: "Eltern zeigen", hide_parents: "Eltern ausblenden", show_siblings: "{n} Geschwister zeigen", hide_siblings: "Geschwister ausblenden",
    show_children: "{n} Kinder zeigen", hide_children: "Kinder ausblenden", show_tree: "Vorfahren von {name} zeigen",
    zoom_in: "Vergrößern", zoom_out: "Verkleinern", fit: "Alles zeigen", focus: "Zurück zur Hauptperson", full: "Vollbild", exit_full: "Vollbild beenden",
    overview: "Übersicht – klicken zum Verschieben", close: "Schließen",
    rel_child: { adopted: "adoptiert", foster: "Pflegekind", step: "Stiefkind" }, rel_parent: { adopted: "Adoptivelternteil", foster: "Pflegeelternteil", step: "Stiefelternteil" },
    rel_title: { adopted: "Adoptivkind der Eltern darüber", foster: "Pflegekind der Eltern darüber", step: "Stiefkind der Eltern darüber" },
    expand_all: "Alles aufklappen", collapse_all: "Alles zuklappen", expand_failed: "Nicht alle Zweige ließen sich öffnen.",
    too_many: "Sehr großer Baum: bei {n} Personen angehalten.",
    copy: "Block kopieren", copied: "Block mit dieser Ansicht kopiert – in eine Seite einfügen.", copy_failed: "Kopieren ist hier nicht erlaubt.",
    hint: "Ziehen zum Verschieben · Strg + Mausrad oder zwei Finger zum Zoomen · Doppelklick auf eine Person zentriert sie",
    hint_full: "Ziehen oder scrollen zum Verschieben · Strg + Mausrad oder zwei Finger zum Zoomen · Doppelklick zentriert",
    tree: "Stammbaum", loading: "Lädt …",
  },
};
export type Texts = (typeof texts)["en"];
export const tr = (sdk: PhoedoxSdk | undefined): Texts => (sdk?.ui.locale().startsWith("de") ? texts.de : texts.en);

/** Fills {name} placeholders. */
export const fill = (s: string, v: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k) => String(v[k] ?? ""));

# Processes from BPMN models (com.phoedox.bpmn)

**Import.** `bpmn.import` reads a BPMN 2.0 file (XML from Signavio, ARIS, Camunda, Bizagi,
bpmn.io …): pass its text as `bpmn`. Try `dry_run: true` first and tell the user what it
would create. People can also import under New → Import → "Process model (BPMN)".

It creates:
- one entry of kind `process` per process (pool) and per subprocess (`part_of` its parent),
- one `process_step` per task, event and gateway (attributes `step_type`, `order` in flow
  order, `description` from the model's documentation), linked `step_of` the process,
- `process_role` entries for lanes (`performed_by`),
- `process_system` entries for data stores and pools without a process (`uses_system`,
  `sends_to` for message flows),
- `flows_to` between steps, with the flow's `label` and `condition`,
- one whiteboard per process (folder Processes) drawn from the model's diagram, each shape
  linked to its entry.

A second import of the same file updates the same entries and the same whiteboard.

**Reading.** `bpmn.process` with a process slug gives the steps in flow order with role,
systems and what follows (with conditions) – use it before you write about a process,
build a prototype per step or check requirements. Without `process` it lists the processes.

**Editing.** Process entries are normal entries: change names and attributes with
`upsert_entity`, add relations with `link_entities` (for example a step to the
requirement it satisfies). The whiteboard is a normal whiteboard (`get_whiteboard`,
`edit_whiteboard`); a new import replaces its drawing, versions keep the old one.

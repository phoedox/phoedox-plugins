<img src="../../docs/branding/tiles/bpmn.svg" width="64" height="64" alt="" align="right">

# Process models (BPMN)

`com.phoedox.bpmn` · version 0.1.0

![An imported purchase process on a whiteboard, with lanes, steps and flows](screenshots/board.webp)

Imports BPMN 2.0 process models into Phoedox: the processes become entries of the knowledge graph and each process gets a whiteboard drawn from the model's diagram. It is the first stage of "From process model to code" (ADR-0094): AI clients read a process step by step, build a prototype per step, check requirements and hand the result over to Git.

## What it adds

- **Import** under New → Import → "Process model (BPMN 2.0)" for `.bpmn` and `.xml` files from Signavio, ARIS, Camunda, Bizagi, bpmn.io and other tools. The dialog shows what would be created before anything is saved.
- **Kinds** `process`, `process_step`, `process_role` and `process_system`, with the relations:
  - `step_of`: step → process;
  - `flows_to`: step → step, with the flow's `label` and `condition`;
  - `performed_by`: step → role or person;
  - `uses_system`: step → system, software, service or database;
  - `part_of`: subprocess → process;
  - `sends_to`: message flows.
- **Whiteboards** – one per process (folder *Processes*), drawn as in the modelling tool:
  - lanes as frames, tasks as boxes, events as circles, gateways as diamonds, data stores and flows with their labels;
  - every shape links to its entry;
  - without a diagram in the file, the steps are laid out left to right by flow, one row per lane.
- **Tools** for AI clients:
  - `bpmn.import` imports a file (`dry_run` only counts);
  - `bpmn.process` describes a process step by step in flow order with role, systems and conditions;
  - `bpmn.guide` explains the mapping.

A second import of the same file updates the same entries and the same whiteboard. Earlier versions of the board stay in its history.

## What is read

| BPMN | Phoedox |
|---|---|
| process, pool with a process | entry `process` (documentation → description) |
| task, user/service/manual/script/send/receive/business rule task | entry `process_step` with `step_type` |
| start, end, intermediate and boundary events (with their trigger) | entry `process_step` (`start_event` …) |
| exclusive, parallel, inclusive, event-based and complex gateways | entry `process_step` (`exclusive_gateway` …) |
| embedded subprocess, call activity | its own `process`, `part_of` the parent |
| lane (also nested lanes) | entry `process_role`, `performed_by` |
| data store | entry `process_system` (`data_store`), `uses_system` |
| pool without a process | entry `process_system` (`partner`) |
| sequence flow (name, condition) | `flows_to` with `label` and `condition` |
| message flow | `sends_to` |
| diagram (BPMNShape, BPMNEdge) | positions and waypoints on the whiteboard |

## Setup

1. A system administrator installs the plugin under **Administration → Plugins** (from the store, or the `.phxp` package).
2. A project owner enables it under **Project settings → Plugins**.

## Permissions

- `graph:read`: reads processes, steps, roles and systems for `bpmn.process`.
- `graph:write:process,process_step,process_role,process_system`: creates and updates only the plugin's own kinds.
- `docs:write:whiteboard`: creates and updates the whiteboard of each process. Its document ids are remembered in the plugin's storage, so a second import updates the same board.

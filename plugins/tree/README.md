<img src="../../docs/branding/tiles/tree.svg" width="64" height="64" alt="" align="right">

# Tree

`com.phoedox.tree` · version 1.0.0

![Devices wired to the router as a tree, each with its live status](screenshots/tree.webp)

A ```tree block for pages and whiteboards: an entry and everything linked to it by one relation, laid out top-down – switches and devices wired to the router, people reporting to their lead, or any hierarchy. Each box shows the entry's live status and opens it.

## What it adds

- **Block** ```` ```tree ```` for pages and whiteboards, interactive in the web app through `<phx-tree>` (it looks again every minute while the page is visible).
- **Tool** `tree.layout` for AI clients: the tree from a root along a relation, with live status.

## Example

`````markdown
```tree
title: Home network
root: @router
relation: wired_to
direction: in
depth: 4
```
`````

- `root` – the entry at the top (a bare `@slug` line works too).
- `relation` – the relation to follow; without one every relation is followed.
- `direction` – `in` (default) collects entries whose relation points *to* the root (devices `wired_to` the router, people `reports_to` their lead); `out` follows the relation from the root (e.g. `parent_of`).
- `depth` – 1 to 8 levels (default 4). A tree shows at most 300 entries.

Publications and shared single pages show only the root's name: entries stay inside the project.

This block used to be built into Phoedox. Pages and whiteboards that already use it keep working: Phoedox installs and enables this plugin where the block is used, or shows which plugin the block needs.

## Setup

1. A system administrator installs the plugin under **Administration → Plugins** (from the store, or the `.phxp` package).
2. A project owner enables it under **Project settings → Plugins**.

## Permissions

- `graph:read` – reads the entries and relations of the tree and their live status.

## Project Notes

- SQL: use sqlc for typed SQL. Edit schema/query files, then run `pnpm generate:sqlc`; do not hand-maintain generated storedb code.

## Source comments

Write source without explanatory comments. Use clear names and focused tests to
express important invariants. Keep rationale in project documentation.

When removing comments, preserve legal notices, shebangs, required type tags,
compiler and tool directives, and comments with a verified external consumer.
Keep the SQL queries' `-- name:` annotations for sqlc. Preserve runtime strings,
docstrings and fixtures, and leave generated and vendored code intact. Remove
spaces and redundant blank lines left by the deletion.

## Pull requests

- Keep **Allow edits from maintainers** enabled so maintainers can update the PR branch when needed.

## Shared Maintainer Skills

Before Crabbox work, read [shared skill installation](.agents/skills/AGENTS.md).

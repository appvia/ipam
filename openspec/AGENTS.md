# Writing OpenSpec specs

This product keeps its specs in OpenSpec format ([ADR-0012](https://github.com/appvia/agentic-delivery/blob/main/docs/ADR-0012-openspec-spec-model.md)). Don't invent another format.

- `specs/<capability>/spec.md` holds the current behaviour. `changes/<change>/` holds a proposal and its spec deltas. Only the archive job writes `changes/archive/`.
- Every requirement and scenario heading ends with its ID in square brackets: `### Requirement: Idle session timeout [AUTH-R007]` and `#### Scenario: Timeout after 15 minutes [AUTH-R007.S1]`. The prefix is the capability folder in upper case, hyphens kept. Write the full ID; never shorten it or wrap it in `<sub>`. Section headings (`## Purpose`, `## Requirements`) carry no ID.
- An ID never changes and is never reused, even after its requirement moves capability or is removed. Cite it in Stories, Bugs, tests and commits.
- A requirement is one `SHALL` sentence with at least one scenario. A scenario is Given, When, Then and nothing else.
- Each canonical `specs/<capability>/spec.md` opens with `## Purpose` (at least 50 characters). A delta that adds a capability opens with that `## Purpose`, and the archive copies it to the new spec; a delta for an existing capability has none. When a capability has a fixed set of options (strategies, modes, statuses, error reasons, exit codes, URL schemes), Purpose holds a table of them, one row each. Requirements and scenarios stay text.
- A change's deltas use the full section titles `## ADDED Requirements`, `## MODIFIED Requirements`, `## REMOVED Requirements` and `## RENAMED Requirements`. MODIFIED repeats the whole requirement with its heading unchanged. RENAMED changes title words, never the ID.
- A change folder also holds `change.yaml` (lane and its reasons, risk, requirement, and `base_hashes` for every requirement it MODIFIES, REMOVES or RENAMES) and, once sliced, `tasks.md` in the ADR-0004 format, whose acceptance items cite scenario IDs.
- A change with `tasks.md` also has `design.md`, with these sections, each `None` when there is nothing to say: `## Decisions` (bullets, one per decision, each `<choice>; <reason>`), `## Interfaces and contracts`, `## Data model`, `## Constitution exceptions` and `## Risks / Trade-offs` (`[risk] → mitigation`). Every ADR it cites as `ADR-NNNN` exists in `docs/adr/`.
- Each Test expectation in `tasks.md` is `<scenario ID> <kind>: ...`, where the kind is `test`, `check`, `review` or `inspection` (constitution C-II.1), and every cited scenario has one.
- State what is true now. Cite IDs instead of copying spec text, and leave history to git.
- `openspec validate --all --strict` and the control plane's ID validator must pass.
- No real data, client identifiers or credentials anywhere under `openspec/`.

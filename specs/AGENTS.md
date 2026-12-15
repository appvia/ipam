# Legacy specs

Specs now live in `openspec/`, in OpenSpec format (`openspec/AGENTS.md`). The folders here, `specs/REQ-NNNNNN-<slug>/`, are earlier Spec Kit specs kept for history.

- Don't add a new folder or file here. A new Requirement becomes an OpenSpec change under `openspec/changes/`.
- Don't renumber or edit acceptance criteria here: Stories, tests and Bugs still cite `specs/<folder>/spec.md#AC-n`, and `openspec/ids-legacy.yaml` maps them to scenario IDs.
- No real data, client identifiers or credentials anywhere under `specs/`.

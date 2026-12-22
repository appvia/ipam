# Appvia Delivery Constitution

> **DRAFT** - not yet ratified. The platform team owns this file. Changes land through a pull request to `appvia/agentic-delivery` and reach product repos through repo-sync.

**Version**: 0.11.0-draft | **Ratified**: pending | **Last amended**: 2026-12-18

This constitution sets the non-negotiables for every Requirement, spec, plan and Story delivered through the spec-driven pipeline. Agents and humans read it before writing a brief, spec, design or Story. A design that breaks a rule here must list the exception, with its fallback, in the change's `design.md`. The G3 approver's `gate:design-approved` on the merged design is the explicit, recorded sign-off for every exception listed there, and only for those; no further approval is needed to build with them.

## Core principles

Each principle bullet carries a stable id, `C-<roman>.<n>` (roman numeral of the heading, then the bullet's 1-based position), that Bugs and other records can cite. Ids are stable: never renumber, and new bullets take the next free number under their heading.

### I. Security baseline

- **C-I.1** Least privilege everywhere: identities, tokens, IAM roles and network paths get only what the change needs.
- **C-I.2** No secrets in source, issues, specs, logs or pull requests. Secrets live in a managed store (GitHub secrets or AWS Secrets Manager) and are rotated.
- **C-I.3** Every dependency is pinned to an exact version. GitHub Actions are pinned by full commit SHA with a version comment.
- **C-I.4** Inputs are validated at system boundaries. Untrusted input never reaches a shell, a query or a template unescaped.
- **C-I.5** Authentication and authorisation changes, new external integrations and anything touching personal data are `risk:high` and need a `security-managers` review at G3.
- **C-I.6** Known critical or high vulnerabilities block a merge unless a recorded exception exists.

### II. Test standards

- **C-II.1** Every acceptance criterion (an OpenSpec scenario, cited by its ID such as `AUTH-R007.S2`) has proof, and the PR maps each one to it. An AC about behaviour is proven by at least one named automated test. An AC about a document's structure (it exists, its Markdown is well formed, its paths and links resolve, it validates against a schema) is proven by a general-purpose tool that CI runs over the repository's documents, such as a Markdown linter, a link checker or a schema validator, never by a test in the product's test suite. If CI has no such tool, the builder may add one; if not, review proves the AC. An AC about what a document or decision says (a spec, an ADR, a runbook) is proven by review against the AC, not by a test. An AC about a static property of code or configuration, which an operator confirms by reading it (the authentication it selects, the versions it pins, the modules it uses, how it names resources), is proven by inspection: the verifier reads the code against the AC, or a general-purpose lint or policy tool that CI runs (such as tflint, a policy-as-code scanner or a validator) enforces it. It is never proven by a script that matches the repository's own source text. The kind follows what the AC is about, not how its scenario is worded. A value the code derives from an input (a location or name taken from a variable) is behaviour that a reader can also confirm, so a test or inspection proves it. Refusing invalid input (a validation, precondition or `check` block) is behaviour: a test proves it by giving the invalid input to the repository's own code and expecting the refusal, never by re-implementing the rule.
- **C-II.2** A Bug fix starts with a failing regression test for the violated scenario that asserts the Bug's Expected behaviour, and the fix follows in a later commit. A Bug that cites a constitution rule (`C-n.m`) instead starts with an automated check that fails while that rule is broken, and the fix follows in a later commit. The check can be a test, a CI job, or a general-purpose lint or policy tool (or a small rule added to one) run over the configuration; that is not the source-text test C-II.6 forbids.
- **C-II.3** Tests are deterministic: no fixed sleeps, no reliance on wall-clock timing, no network calls to real third-party services.
- **C-II.4** CI runs the full test suite on every pull request. A red build is never merged.
- **C-II.5** Tests may not be skipped, deleted or weakened to make a build pass.
- **C-II.6** Tests prove the product, not themselves. A test does not assert on prose: it reads a document only when code or tooling consumes it (a schema, generated output, an executed example). A test never reads Markdown documentation, whether to match its wording or to check its headings, links or structure. A test exercises the repository's own code; it does not prove an AC by running behaviour defined inside the test itself, such as a reference implementation of a contract the product does not yet implement. Shared fakes and test doubles for the product's dependencies are fine. A test does not match the repository's own source or configuration text (searching a file for a setting, a pin or a name): that property is proven by inspection. A test that checks a fixed string the code writes proves nothing; check what changes when the input changes (a value the code derives, or a command it refuses to run).
- **C-II.7** A Story's Test expectations say what the build must prove in the repository, never how: they name no fakes, stubs or scripts that search the repository's files, and they never restate a constitution rule. Work only a person can do outside the repository goes in Constraints ("before the work that relies on it, a person …") or in a `Human-only` item the Story is Blocked by. Constraints and Test expectations ask for nothing beyond the cited scenarios. A Constraint states a limit or an approved decision, never how to build it (not "build X from Y"). Test expectations name each scenario's proof kind (`<scenario ID> test: …`, `<scenario ID> inspection: …`), and it is one C-II.1 allows for that scenario. Where C-II.1 allows more than one kind, the Story's choice binds the build and the verifier.

### III. Technology choice

- **C-III.1** Any language, framework or platform may be used.
- **C-III.2** The product's stack is chosen in the design stage and recorded, with the reason, in an ADR under `docs/adr/` that the change's `design.md` cites. It is approved at G3 with the design.
- **C-III.3** Every language, SDK and tool the repo uses (compilers, runtimes, linters, formatters, generators, CLIs) is declared in `mise.toml` with an exact version and locked in a committed `mise.lock` for every CI platform. Tools come from mise backends that verify downloads; the `asdf` and `vfox` plugin backends are not used.
- **C-III.4** CI installs those tools only through mise from `mise.toml` and `mise.lock` in locked mode (for example `jdx/mise-action` with `MISE_LOCKED=1`), and pins no tool version anywhere else; a lint or setup action uses the binary mise installed. CI builds, tests and lints on every pull request. The pipeline's pr-verify and F4 checks read those CI results.
- **C-III.5** Language package dependencies keep their ecosystem lockfile (`go.sum`, `package-lock.json`, `.terraform.lock.hcl`). Anything else mise cannot install is an exception listed in the change's `design.md`, which G3 approves. The one standing exception is a download that a platform tool pack in `appvia/agentic-delivery` allows for a stack the product's registry entry lists, such as the Playwright browsers of the `frontend` pack: the platform team approved the pack, so the design lists no exception for it.
- **C-III.6** When an org skill exists for the stack (for example `typescript-node` or `terraform-module`), the design names it. When none exists, the design states the build, test and lint commands explicitly, and a new skill can be proposed to `appvia/agent-skills`.
- **C-III.7** Infrastructure as code is never applied by agents.

### IV. Accessibility

- **C-IV.1** User-facing interfaces meet **WCAG 2.2 level AA**.
- **C-IV.2** Accessibility is part of a Story's acceptance criteria, not a later pass. Automated checks run in CI where the stack supports them.

### V. Data handling

- **C-V.1** No real data, client identifiers or credentials in issues, specs, tests or fixtures; production data never leaves production unmasked.
- **C-V.2** Fixtures use synthetic data that can't be traced to a person or client.
- **C-V.3** Personal data is collected only when a spec states the purpose, retention period and lawful basis.

## Delivery rules

- Specs follow OpenSpec as `openspec/AGENTS.md` describes: canonical specs under `openspec/specs/`, one change folder per Requirement under `openspec/changes/`. Nobody invents another format.
- Acceptance criteria are OpenSpec scenarios, each with a stable ID (`AUTH-R007.S2`), written as Given/When/Then. Non-functional requirements carry a number and a unit.
- One Story is one repo, one agent session and one pull request, at size M or smaller.
- Agents (the model-driven stages) write only through safe outputs or draft pull requests. They never merge, approve or apply gate labels. The router is not an agent: it merges delivery pull requests and applies labels by fixed rules.

## Governance

- This constitution overrides local conventions when they conflict.
- An amendment is a pull request that states the change, the reason and the migration for in-flight work. The platform team and at least one product owner approve it.
- Versions follow semantic versioning: MAJOR removes or redefines a principle, MINOR adds one, PATCH clarifies wording.
- While the version is 0.x and marked `-draft`, the constitution is not ratified: a MINOR bump may also remove or redefine a principle. Ratification sets 1.0.0, and the MAJOR rule applies from then on.

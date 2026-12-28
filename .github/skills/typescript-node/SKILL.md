---
name: typescript-node
description: Use when building, testing or fixing a TypeScript service or library on Node 24 LTS that installs with npm ci. Covers the test, lint and typecheck loop plus Appvia type, error and test conventions. Load with the programming skill.
---

# TypeScript on Node 24 LTS

## Setup

- Node 24 LTS. Respect `.nvmrc`, `.node-version` or `mise.toml` if the repo has one.
- Install with `npm ci`. Never `npm install` in CI or in an agent run, because it rewrites `package-lock.json`.
- Don't add a dependency unless the Story needs it. If you must, pin an exact version (no `^` or `~`).

## The loop

Run these before every commit, and fix what fails before moving on:

1. `npm run typecheck` (or `npx tsc --noEmit` if there is no script)
2. `npm run lint`
3. `npm test`

Read `package.json` scripts first. Use the repo's own script names; don't invent new ones.

## Type rules

These apply to new and changed code. Follow `tsconfig.json`; don't loosen it.

- No `any`. Use `unknown` and narrow it.
- No type assertions (`as Foo`, `as unknown as Foo`) and no non-null assertions (`x!`). Narrow instead. `as const` and `satisfies` are fine.
- No `@ts-ignore`. A `@ts-expect-error` needs a reason comment on the same line.
- Model outcomes as discriminated unions (a `kind` field) and end every `switch` on one with `default: assertNever(x)` (a helper typed `(x: never) => never`), so a new variant fails to compile.
- Prefer `readonly` properties and `readonly T[]`. Mutate only where mutation is the point (a builder, a cache).
- Use `as const` objects with literal union types instead of `enum`.
- Brand IDs that must not be mixed: `type UserId = string & { readonly __brand: "UserId" }`.
- Use `import type` for type-only imports. Prefer named exports, unless a framework needs a default export.
- Parse external input (HTTP bodies, files, environment, queue messages) once at the boundary with the schema library the repo already uses. Pass typed values inward.

## Error conventions

- Throw `Error` subclasses with a stable `code` field, for example `class NotFoundError extends Error { code = "NOT_FOUND" }`.
- Never throw strings. Never swallow an error with an empty `catch`.
- A `catch` either narrows with `instanceof` and handles each case it knows, or rethrows. Logging and carrying on is swallowing. Catch-all handling belongs only at the top-level boundary (the CLI entry point or the HTTP error handler).
- Return a result union for an expected failure the direct caller handles. Throw for failures that cross several layers.
- Give every network call a timeout, for example `AbortSignal.timeout(ms)` with `fetch`.
- At an HTTP boundary, map error codes to status codes in one place. Don't scatter `res.status(...)` calls.
- Validate input only at system boundaries (HTTP handlers, queue consumers, CLI args). Trust types inside.

## Test conventions

- Tests sit next to the code (`foo.test.ts`) or under `test/`, mirroring `src/`. Follow what the repo already does.
- Name a test after the behaviour, and cite the acceptance criterion's scenario ID when there is one: `it("TENANT-R002.S1 rejects invites from non-admins")`.
- Every bug fix starts with a failing regression test.
- No fixed sleeps. Await the event or use fake timers.
- Mock at the edge (network, clock, filesystem), not the module under test.

## Data rule

Never put real data, client identifiers or credentials in any issue, spec, plan, test fixture, commit or log. Use made-up names (`tenant-a`, `user@example.com`) and obviously fake secrets (`dummy-token`).

# Design

## Decisions

- Add `--ids-only` only to `pool list`; its dedicated mode avoids changing table or JSON rendering.
- Reject an explicitly supplied output flag before backend selection; this keeps the incompatible option combination a usage error and preserves the default table setting.
- Reuse `ListPools` ordering and unsupported-schema handling; the CLI prints no header or record data beyond each returned ID.

## Interfaces and contracts

`cmd/ipam/commands.go` adds the `pool list --ids-only` boolean flag and the incompatible-flag usage contract. `cmd/ipam/main_test.go` provides the observable stdout, exit-status and no-backend-access evidence.

## Data model

None; pool documents and public Go types remain unchanged.

## Constitution exceptions

None.

## Risks / Trade-offs

- [risk] A global output default could incorrectly appear compatible with `--ids-only` → distinguish whether `--output` was explicitly supplied before selecting a backend.
- [risk] ID-only output could bypass existing partial-list diagnostics → retain the existing `ListPools` warning path and change only successful stdout rendering.

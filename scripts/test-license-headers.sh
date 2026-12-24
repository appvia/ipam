#!/usr/bin/env bash
# Copyright 2026 Appvia Ltd.
# SPDX-License-Identifier: Apache-2.0

# Scenario tests for license-headers.sh: check mode, insertion, shebangs, idempotence and partial headers.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

pass=0
failures=0
ok() { echo "PASS: $*"; pass=$((pass + 1)); }
bad() { echo "FAIL: $*" >&2; failures=$((failures + 1)); }

HEADERS="$ROOT/scripts/license-headers.sh"
YEAR="$(date +%Y)"
cd "$TMP"
git init -q .
printf 'package main\n' >main.go
printf '#!/usr/bin/env bash\necho hi\n' >run.sh
chmod +x run.sh
printf '# Title\n' >README.md
mkdir -p x/testdata
printf 'package fixture\n' >x/testdata/f.go
git add .

# (a) check mode: rc 1, names the unheadered files, changes nothing.
set +e
"$HEADERS" --check >"$TMP/a.out" 2>&1
rc=$?
set -e
if [ "$rc" -eq 1 ] && grep -qF 'missing license header: main.go' "$TMP/a.out" &&
  grep -qF 'missing license header: run.sh' "$TMP/a.out" && ! grep -qF 'README.md' "$TMP/a.out" &&
  ! grep -qF 'testdata' "$TMP/a.out" && [ "$(cat main.go)" = 'package main' ]; then
  ok "check: rc 1, lists main.go and run.sh only, no change"
else bad "check scenario (rc=$rc)"; cat "$TMP/a.out" >&2; fi

# (b) fix mode: Go header on top with a blank line, shell header after the shebang, mode kept.
"$HEADERS" >/dev/null
want_go="// Copyright $YEAR Appvia Ltd."$'\n'"// SPDX-License-Identifier: Apache-2.0"$'\n\n'"package main"
want_sh="#!/usr/bin/env bash"$'\n'"# Copyright $YEAR Appvia Ltd."$'\n'"# SPDX-License-Identifier: Apache-2.0"$'\n\n'"echo hi"
if [ "$(cat main.go)" = "$want_go" ] && [ "$(cat run.sh)" = "$want_sh" ] && [ -x run.sh ] &&
  [ "$(cat README.md)" = '# Title' ] && [ "$(cat x/testdata/f.go)" = 'package fixture' ]; then
  ok "fix: headers inserted, shebang first, mode kept, md/testdata untouched"
else bad "fix scenario"; cat main.go run.sh >&2; fi

# (c) idempotent: second run adds nothing and check passes.
before="$(cat main.go run.sh)"
"$HEADERS" >"$TMP/c.out"
if [ ! -s "$TMP/c.out" ] && [ "$(cat main.go run.sh)" = "$before" ] && "$HEADERS" --check; then
  ok "idempotent: rerun is a no-op, check rc 0"
else bad "idempotent scenario"; fi

# (d) partial headers: check flags them; fix adds only the missing line, in the file's comment style.
printf '# SPDX-License-Identifier: Apache-2.0\nlocals {}\n' >spdx-only.tf
printf '// Copyright 2025 Appvia Ltd.\n\npackage partial\n' >copyright-only.go
git add spdx-only.tf copyright-only.go
set +e
"$HEADERS" --check >"$TMP/d.out" 2>&1
rc=$?
set -e
want_tf="# Copyright $YEAR Appvia Ltd."$'\n'"# SPDX-License-Identifier: Apache-2.0"$'\n'"locals {}"
want_go2="// Copyright 2025 Appvia Ltd."$'\n'"// SPDX-License-Identifier: Apache-2.0"$'\n\n'"package partial"
if [ "$rc" -eq 1 ] && grep -qF 'incomplete license header: spdx-only.tf' "$TMP/d.out" &&
  grep -qF 'incomplete license header: copyright-only.go' "$TMP/d.out" &&
  "$HEADERS" >/dev/null && [ "$(cat spdx-only.tf)" = "$want_tf" ] &&
  [ "$(cat copyright-only.go)" = "$want_go2" ] && "$HEADERS" --check; then
  ok "partial: flagged, completed without duplicates, check rc 0"
else bad "partial scenario (rc=$rc)"; cat "$TMP/d.out" spdx-only.tf copyright-only.go >&2; fi

# (e) boundary: a lone copyright line on line 10 is repaired once and then passes.
{ for i in 1 2 3 4 5 6 7 8 9; do echo "# note $i"; done; echo '# Copyright 2025 Appvia Ltd.'; echo 'x: 1'; } >edge.yml
git add edge.yml
"$HEADERS" >/dev/null
first="$(cat edge.yml)"
"$HEADERS" >"$TMP/e.out"
if [ "$(sed -n 11p edge.yml)" = '# SPDX-License-Identifier: Apache-2.0' ] && [ ! -s "$TMP/e.out" ] &&
  [ "$(cat edge.yml)" = "$first" ] && "$HEADERS" --check; then
  ok "boundary: SPDX added after line-10 copyright, rerun no-op, check rc 0"
else bad "boundary scenario"; cat edge.yml "$TMP/e.out" >&2; fi

# (f) agentic-delivery synced files are skipped; other workflow files are still checked.
mkdir -p .github/workflows .github/ISSUE_TEMPLATE .specify/presets/appvia openspec/changes/REQ-1-x openspec/changes/archive/REQ-2-y
printf 'lane: 2\n' | tee openspec/changes/REQ-1-x/change.yaml >openspec/changes/archive/REQ-2-y/change.yaml
printf 'a: 1\n' >openspec/other.yaml
printf 'name: agentic-relay\n' >.github/workflows/agentic-relay.yml
printf 'name: Story\n' >.github/ISSUE_TEMPLATE/story.yml
printf 'id: appvia\n' >.specify/presets/appvia/preset.yml
printf 'name: other\n' >.github/workflows/other.yml
git add .github .specify openspec
set +e
"$HEADERS" --check >"$TMP/f.out" 2>&1
rc=$?
set -e
if [ "$rc" -eq 1 ] && grep -qF 'missing license header: .github/workflows/other.yml' "$TMP/f.out" &&
  grep -qF 'missing license header: openspec/other.yaml' "$TMP/f.out" &&
  ! grep -qE 'agentic-relay|story.yml|preset.yml|change.yaml' "$TMP/f.out"; then
  ok "synced: agentic-delivery files skipped, other workflow flagged"
else bad "synced scenario (rc=$rc)"; cat "$TMP/f.out" >&2; fi

# (g) mise dependency graphs are generated, digest-checked third-party metadata.
"$HEADERS" >/dev/null
mkdir -p .mise/locks/npm-example/1.2.3
printf "lockfileVersion: '9.0'\n" >.mise/locks/npm-example/1.2.3/aube-lock.yaml
git add .mise/locks/npm-example/1.2.3/aube-lock.yaml
before="$(cat .mise/locks/npm-example/1.2.3/aube-lock.yaml)"
if "$HEADERS" --check && "$HEADERS" >"$TMP/g.out" && [ ! -s "$TMP/g.out" ] &&
  [ "$(cat .mise/locks/npm-example/1.2.3/aube-lock.yaml)" = "$before" ]; then
  ok "mise: generated dependency graph skipped without changing its digest"
else bad "mise dependency graph scenario"; fi

echo "passed=$pass failed=$failures"
[ "$failures" -eq 0 ]

# Threat model

## Scope

This model covers `ipam pool list --label key=value` from local CLI argument parsing through backend-backed `Client.ListPools` and table or JSON rendering. The change does not add a backend, credential source, stored-data mutation or public library method.

## Assets and trust boundaries

| Asset | Trust boundary | Security property |
| --- | --- | --- |
| Pool IDs, metadata and output | Untrusted command-line arguments enter the CLI process | List visibility is no broader than an unfiltered `pool list` |
| Backend identity and stored pool documents | CLI process reads through the configured storage backend | Existing authentication, authorisation and backend validation remain authoritative |
| CLI diagnostics and process status | CLI process writes to stdout and stderr | Invalid selectors do not trigger a read and diagnostics do not expose credentials |
| Stored pool inventory | The read-only list command crosses into the backend API | Selection cannot create, update or delete data |

## Threats

| Area | Threat | Entry point | Impact | Likelihood | Mitigation carried by the design or Story |
| --- | --- | --- | --- | --- | --- |
| Authentication | A label filter is treated as a different authentication context | `pool list --label` | A caller could falsely appear to bypass backend authentication | Low | Reuse the existing command client creation and backend URL handling; no new credential, opener or bypass path |
| Authorisation | Filtering is mistaken for an access-control boundary or leaks records the same caller cannot otherwise list | Selected pool labels | Disclosure or an incorrect assurance about access control | Low | Perform filtering only on the result of the caller's existing authorised `ListPools`; preserve the library API and do not interpret labels as roles |
| Data exposure | A filtered inventory is read as complete, or diagnostic output includes sensitive backend data | CLI flags, stdout and stderr | Operators make decisions from incomplete data or logs expose metadata | Low | Keep selector semantics visible in help, preserve unfiltered behaviour, and reuse diagnostics that redact backend details; do not echo returned pool documents in errors |
| Input handling | Malformed, duplicate or ambiguously parsed selectors reach comparison logic | `--label` | Unexpected matches, partial reads or inconsistent exit status | Low | Parse before opening the backend with the existing structural parser, split only at the first `=`, reject empty and repeated keys, and compare exact Go strings |
| Secrets | A selector is stored or logged as if it were a safe configuration value | `--label` and diagnostics | Persistent or incidental disclosure of operator input | Low | Keep filters process-local, never persist or add them to backend queries, and continue the existing prohibition on echoing backend URLs or credentials |
| Audit | A read-only filtered listing is mistaken for a complete inventory or audited access decision | CLI output | Inaccurate audit evidence and missing records in downstream reasoning | Low | State the selected output contract in help and retain the existing unfiltered command; no audit event or security decision is created by this change |

## Residual risk

The configured backend remains responsible for authentication, authorisation and audit of reads. This change does not strengthen or weaken those controls. Exact in-memory comparison avoids query and template injection, while the retained `ListPools` call preserves existing partial-result and unsupported-schema visibility.

## Risk rating

low

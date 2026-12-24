# Clarifications

- Q-REQ-218-1: The person identifier is a pseudonymous stable directory ID; no name or email is stored. Settled by recommendation accepted by `matt-FFFFFF` (issue author), at https://github.com/appvia/ipam/issues/218#issuecomment-8038538036.
- Q-REQ-218-2: Only platform operators may read the requester identity. Settled by `matt-FFFFFF` (product owner), at https://github.com/appvia/ipam/issues/218#issuecomment-8038522127.
- Q-REQ-218-3: Cover new allocations only; retain the requester reference for the allocation lifetime and remove it on release; do not add requester removal requests. Settled by recommendation accepted by `matt-FFFFFF` (issue author), at https://github.com/appvia/ipam/issues/218#issuecomment-8038538036.

# Clarifications

## Answered blockers

- **Q-REQ-222-1:** Store a directory ID or opaque pseudonym, not a name or work email. Settled by the authorized issue author in the product-owner role. [Answer](https://github.com/appvia/ipam/issues/222#issuecomment-8040650189)
- **Q-REQ-222-2:** Apply requester recording to new allocations only; retain the requester only while the allocation exists and delete it on release. Settled by the authorized issue author in the product-owner role. [Answer](https://github.com/appvia/ipam/issues/222#issuecomment-8040650189)
- **Q-REQ-222-3:** Limit requester read and search access to platform-team operators. Settled by the authorized issue author in the product-owner role. [Answer](https://github.com/appvia/ipam/issues/222#issuecomment-8040650189)

## Review corrections

- **R1:** Requester fields are unavailable to environment and reader identities; the design SHALL enforce this through an explicit storage or interface boundary. Accepted by the stage reviewer. [Review](https://github.com/appvia/ipam/pull/223#issuecomment-8040818893)
- **R2:** The allocation request is the source of the directory ID or opaque pseudonym, and each first-time allocation requires it. Accepted by the stage reviewer. [Review](https://github.com/appvia/ipam/pull/223#issuecomment-8040818893)

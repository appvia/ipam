# Backends

## Purpose

Backends give the IPAM library and CLI a place to keep pool and allocation documents. A caller selects memory, a local directory, Amazon S3 or Azure Blob Storage with one backend URL or by constructing a backend directly, and every backend offers the same conditional create, replace, delete and list operations so concurrent writers never silently overwrite each other. Endpoints outside the verified support boundary are refused unless the caller explicitly accepts the risk.

## Requirements

### Requirement: BACKENDS-R001 Open storage from a backend URL

The library SHALL open storage with `OpenStorage` and an IPAM client with `Open` from one backend URL that selects memory, a local directory, an S3 bucket or an Azure Blob container.

#### Scenario: BACKENDS-R001.S1 Memory URL gives a usable store

- **GIVEN** `mem://`
- **WHEN** a caller invokes `OpenStorage`
- **THEN** it returns an in-memory store that can create and read an object with its returned version

#### Scenario: BACKENDS-R001.S2 File URL gives a usable local store

- **GIVEN** a file URL naming a directory under an existing temporary directory
- **WHEN** a caller invokes `OpenStorage`
- **THEN** it returns a local store that can create and read an object with its returned version

#### Scenario: BACKENDS-R001.S3 Open returns a client for a memory URL

- **GIVEN** `mem://`
- **WHEN** a caller invokes `Open`
- **THEN** it returns a non-nil client without an error

#### Scenario: BACKENDS-R001.S4 Open applies client options

- **GIVEN** a backend URL that opens successfully and client options
- **WHEN** a caller invokes `Open`
- **THEN** the client is constructed over that backend with the supplied options

#### Scenario: BACKENDS-R001.S5 Open propagates opening errors

- **GIVEN** a backend URL that fails to open
- **WHEN** a caller invokes `Open` rather than `OpenStorage`
- **THEN** it returns no client and propagates the opening error unchanged

#### Scenario: BACKENDS-R001.S6 Scheme case is ignored

- **GIVEN** a supported scheme written in any letter case, such as `MEM://`, `File:///tmp/data` or `S3://bkt`
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the URL is handled exactly as its lowercase-scheme form, and host, path and query rules are unchanged

### Requirement: BACKENDS-R002 Reject malformed backend URLs

The library SHALL reject a backend URL that is empty, malformed, of an unsupported scheme or carries parts its scheme does not allow with `ErrInvalidArgument`.

#### Scenario: BACKENDS-R002.S1 Empty, unsupported or opaque URLs are rejected

- **GIVEN** an empty or whitespace-only URL, surrounding whitespace, a raw control character, an absent scheme, an unsupported scheme, or an opaque target such as `s3:bkt/p`
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R002.S2 User information and fragments are rejected

- **GIVEN** a file or cloud backend URL carrying user information or a fragment
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R002.S3 Memory URL with extra parts is rejected

- **GIVEN** a memory URL with a host, a nonempty path, or a nonempty query
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R002.S4 Invalid file URL target is rejected

- **GIVEN** a file URL with a host, a relative or opaque path, or only the filesystem root
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R002.S5 File URL query is rejected

- **GIVEN** a file URL with a nonempty query
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R002.S6 Bare query marker on file or memory URL is rejected

- **GIVEN** a file or memory URL ending with a bare `?`
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument` even though the query has no contents

#### Scenario: BACKENDS-R002.S7 Unparseable URL is reported as malformed

- **GIVEN** a URL that cannot be parsed, such as `s3://bkt/%zz` with an invalid percent escape in its path
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument` and the explanation `URL is malformed`

### Requirement: BACKENDS-R003 Validate backend URL paths

The library SHALL reject file, S3 and Azure URL paths that contain empty, dot or traversal segments, backslashes or control bytes, or an object prefix longer than 512 decoded bytes, with `ErrInvalidArgument`.

#### Scenario: BACKENDS-R003.S1 Doubled path separator is rejected

- **GIVEN** a doubled path separator anywhere in a nonempty directory, prefix or Azure account-form container path, including at its end, such as `file:///tmp//data`, `s3://bkt/a//` or `azblob://acct.blob.core.windows.net/cnt//`
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R003.S2 Dot segments are rejected

- **GIVEN** a backend path containing a `.` or `..` segment, including percent-encoded traversal
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument` rather than resolving the traversal

#### Scenario: BACKENDS-R003.S3 Backslash is rejected

- **GIVEN** a file, S3 or Azure URL path containing a raw or percent-encoded backslash
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R003.S4 Encoded control byte is rejected

- **GIVEN** a file, S3 or Azure URL path containing a percent-encoded ASCII control byte below 32 or equal to 127
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the decoded control byte causes rejection with `ErrInvalidArgument`

#### Scenario: BACKENDS-R003.S5 Overlong prefix is rejected

- **GIVEN** an S3 or Azure object prefix exceeding 512 bytes after URL decoding and removal of the optional outer path separators, where the Azure account-form limit excludes the container name
- **WHEN** a caller supplies the URL in either S3 or Azure form
- **THEN** URL validation fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R003.S6 512-byte prefix is accepted

- **GIVEN** otherwise valid S3 or Azure configuration and a valid prefix of exactly 512 decoded bytes
- **WHEN** the caller opens the URL
- **THEN** the prefix length is accepted by URL validation

### Requirement: BACKENDS-R004 Decode backend URL paths

The library SHALL derive the selected directory or object prefix from the decoded URL path without its optional trailing slash, converting Windows drive paths only on Windows.

#### Scenario: BACKENDS-R004.S1 Percent-encoded characters are decoded

- **GIVEN** an otherwise valid file, S3 or Azure URL path containing percent-encoded characters
- **WHEN** the URL is opened
- **THEN** escaped characters have their decoded meaning in the selected directory or object prefix
- **AND** an encoded `/` acts as a path separator, so `s3://bkt/a%2Fb` selects prefix `a/b`

#### Scenario: BACKENDS-R004.S2 Trailing slash is not part of the target

- **GIVEN** an otherwise valid file, S3 or Azure URL with an optional trailing slash
- **WHEN** the URL is opened
- **THEN** the trailing slash is not part of the selected directory or object prefix

#### Scenario: BACKENDS-R004.S3 Windows drive paths

- **GIVEN** a valid file URL path
- **WHEN** its directory is selected
- **THEN** a Windows drive path such as `/C:/Users/x` becomes `C:/Users/x` on Windows and stays `/C:/Users/x` elsewhere
- **AND** ordinary paths stay rooted, and a bare `/C:` is not converted into a drive directory

### Requirement: BACKENDS-R005 Select S3 targets from URLs

The library SHALL map an `s3://` URL to a bucket, an optional object prefix and the optional `region`, `endpoint` and `path_style` settings without sending a network request.

#### Scenario: BACKENDS-R005.S1 Bucket and prefix selection

- **GIVEN** valid S3 configuration
- **WHEN** a caller supplies `s3://bkt`, `s3://bkt/` or `s3://bkt/a/b/`
- **THEN** the selected bucket is `bkt` and the respective object prefix is empty, empty or `a/b`

#### Scenario: BACKENDS-R005.S2 Query settings reach the S3 backend

- **GIVEN** an S3 URL with `region=eu-west-1`, `endpoint=https://s3.example.test:9000` and `path_style=true`, opened with unverified-backend consent
- **WHEN** the URL is opened
- **THEN** those settings are supplied to the S3 backend
- **AND** `path_style=false` selects non-path-style addressing

#### Scenario: BACKENDS-R005.S3 S3 opening sends no request

- **GIVEN** S3 credentials, a region and a configured HTTP service endpoint, with unverified-backend consent where the endpoint is unverified
- **WHEN** a caller invokes `OpenStorage`
- **THEN** it constructs an S3 store without sending a request to that endpoint

#### Scenario: BACKENDS-R005.S4 Endpoint path is accepted

- **GIVEN** otherwise valid S3 configuration
- **WHEN** an otherwise valid HTTP or HTTPS endpoint includes a path and no query marker
- **THEN** the endpoint path passes URL validation

#### Scenario: BACKENDS-R005.S5 Bare query marker on S3 URL is accepted

- **GIVEN** otherwise valid S3 configuration
- **WHEN** the backend URL ends in a bare `?`
- **THEN** URL validation accepts it as having no S3 query settings

### Requirement: BACKENDS-R006 Validate S3 URLs

The library SHALL reject an S3 URL whose bucket host, query keys, region, `path_style` value or endpoint is invalid with `ErrInvalidArgument` during URL validation.

#### Scenario: BACKENDS-R006.S1 Invalid bucket host

- **GIVEN** an S3 URL whose bucket host is empty, uppercase, non-ASCII, includes a port, is an IP literal, or is otherwise not 3 to 63 ASCII characters that start and end with a lowercase letter or digit and contain only lowercase letters, digits, dots or hyphens
- **WHEN** a caller invokes `OpenStorage`
- **THEN** URL validation fails with `ErrInvalidArgument` before backend configuration can mask the error

#### Scenario: BACKENDS-R006.S2 Unknown, repeated or malformed query parameters

- **GIVEN** an S3 URL with an unknown query key, a repeated query parameter or malformed query encoding
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument`
- **AND** the only accepted keys are `region`, `endpoint` and `path_style`, each with one value

#### Scenario: BACKENDS-R006.S3 Invalid region

- **GIVEN** an S3 URL with an explicit region
- **WHEN** the region is empty or does not consist of two lowercase ASCII letters followed by one or more hyphen-separated lowercase letter groups and a final hyphen-separated decimal number
- **THEN** URL validation fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R006.S4 Non-boolean path_style

- **GIVEN** an S3 URL with `path_style`
- **WHEN** its value is anything other than the literal `true` or `false`, including an empty value
- **THEN** URL validation fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R006.S5 Invalid endpoint value

- **GIVEN** an S3 endpoint value without an HTTP or HTTPS scheme or host, or containing user information, a nonempty query or a fragment
- **WHEN** a caller invokes `OpenStorage`
- **THEN** URL validation fails with `ErrInvalidArgument`

### Requirement: BACKENDS-R007 Select Azure Blob targets from URLs

The library SHALL map an `azblob://` account-form URL to an account URL, container and prefix with a configured credential source, and a container-form URL to a container and prefix with a loopback emulator connection string.

#### Scenario: BACKENDS-R007.S1 Account-form selection

- **GIVEN** an Azure account-form URL such as `azblob://acct.blob.core.windows.net/cnt/p/q` and a configured credential source
- **WHEN** the URL is opened
- **THEN** it selects account URL `https://acct.blob.core.windows.net`, container `cnt` and prefix `p/q`

#### Scenario: BACKENDS-R007.S2 Container-form selection

- **GIVEN** a container-form URL such as `azblob://cnt/p`, a supported loopback emulator connection string in `AZURE_STORAGE_CONNECTION_STRING` and unverified-backend consent
- **WHEN** a caller invokes `OpenStorage`
- **THEN** it returns an Azure Blob store
- **AND** a bare `azblob://cnt` selects container `cnt` and an empty prefix

#### Scenario: BACKENDS-R007.S3 Account form without a credential source

- **GIVEN** an Azure account-form URL and no available credential source with CLI authentication disabled
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R007.S4 Container form without a connection string

- **GIVEN** an Azure container-form URL and no connection string
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument`

### Requirement: BACKENDS-R008 Validate Azure Blob URLs

The library SHALL reject an Azure URL whose account host, container name, port or query is invalid with `ErrInvalidArgument`.

#### Scenario: BACKENDS-R008.S1 Invalid account host

- **GIVEN** an Azure URL host containing a dot
- **WHEN** it is not exactly a lowercase ASCII alphanumeric account name of 3 to 24 characters followed by `.blob.core.windows.net`
- **THEN** URL validation fails with `ErrInvalidArgument`, and foreign hosts and suffix-spoofing hosts are not accepted

#### Scenario: BACKENDS-R008.S2 Invalid container name

- **GIVEN** either Azure URL form
- **WHEN** the container is missing, has fewer than 3 or more than 63 characters, contains anything other than lowercase ASCII letters, digits and single interior hyphens, or starts or ends with a hyphen
- **THEN** URL validation fails with `ErrInvalidArgument`

#### Scenario: BACKENDS-R008.S3 Any Azure query is rejected

- **GIVEN** either Azure URL form with any query, including a bare `?` or SAS parameters
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the call fails with `ErrInvalidArgument` even if an otherwise usable credential source or emulator connection string is configured

#### Scenario: BACKENDS-R008.S4 Azure host port is rejected

- **GIVEN** an Azure account-form or container-form URL whose host carries a port, including `azblob://cnt:10000/p`
- **WHEN** a caller invokes `OpenStorage`
- **THEN** URL validation fails with `ErrInvalidArgument` and the explanation `azblob host must not carry a port`

### Requirement: BACKENDS-R009 Report URL errors without disclosing configuration

The library SHALL report URL validation failures as `ipam: invalid argument: <reason>` with a fixed reason that copies no host, bucket, container, path, query or secret text from the rejected configuration.

#### Scenario: BACKENDS-R009.S1 Fixed reason without URL echo

- **GIVEN** any URL rejected by URL validation
- **WHEN** the caller reads the error
- **THEN** its text has the form `ipam: invalid argument: <reason>`, where the reason is fixed and may name the backend type (`s3`, `azblob`, `file`, `mem`) but copies no text from the URL's host, bucket, container, path or query

#### Scenario: BACKENDS-R009.S2 Secrets are not echoed

- **GIVEN** rejected URLs containing credentials in user information, unknown query parameters, malformed query values or fragments, or a rejected Azure connection string containing an account key
- **WHEN** the caller reads the returned error text
- **THEN** those secret values are not echoed

#### Scenario: BACKENDS-R009.S3 Empty segment hint

- **GIVEN** a URL rejected for an empty path segment
- **WHEN** the caller reads its error
- **THEN** the explanation identifies `empty segment ('//')`, explains that a trailing slash in a variable such as `$TMPDIR` can cause it, suggests `${TMPDIR%/}`, and does not echo the host or path

#### Scenario: BACKENDS-R009.S4 No trailing-slash hint for dot segments

- **GIVEN** a URL rejected for a dot or dot-dot segment
- **WHEN** the caller reads its error
- **THEN** it does not carry the `$TMPDIR` trailing-slash hint

### Requirement: BACKENDS-R010 Classify backend construction failures

The library SHALL classify every S3 backend, Azure backend and Azure credential construction failure from `OpenStorage` as `ipam.ErrInvalidArgument` while keeping the cause in the error chain, and SHALL preserve local backend constructor errors unclassified.

#### Scenario: BACKENDS-R010.S1 Cloud construction errors are invalid arguments

- **GIVEN** any error from constructing the S3 backend, the Azure backend or an Azure credential
- **WHEN** `OpenStorage` returns the failure
- **THEN** `errors.Is` matches `ipam.ErrInvalidArgument` while the original cause remains in the error chain, and the backend explanation follows `ipam: invalid argument: ` with an `azblob: invalid argument: ` prefix folded to `azblob:`
- **AND** both sentinels match with `errors.Is` when the cause carries `azblob.ErrInvalidArgument`, Azure credential errors that do not match `azblob.ErrInvalidArgument` carry the `azblob credential:` prefix, a missing S3 region keeps the region-required explanation and a rejected non-loopback Azure connection string keeps `azblob.ErrInvalidArgument`

#### Scenario: BACKENDS-R010.S2 Local constructor errors keep their identity

- **GIVEN** a syntactically valid file URL whose local backend constructor fails
- **WHEN** a caller invokes `OpenStorage`
- **THEN** the failure preserves the constructor error's identity rather than being classified as `ipam.ErrInvalidArgument`

### Requirement: BACKENDS-R011 Classify backend support

The library and CLI SHALL classify each valid backend selection as verified or unverified by its scheme and selected endpoint host, as a policy decision that is not a live safety test.

#### Scenario: BACKENDS-R011.S1 S3 without endpoint is verified

- **GIVEN** a valid `s3://` selection with no endpoint override
- **WHEN** either library URL-opening entry point or a backend-using command classifies it
- **THEN** it is verified and needs no unverified-backend opt-in

#### Scenario: BACKENDS-R011.S2 Amazon endpoints are verified

- **GIVEN** valid S3 selections with endpoint hosts matching each of `*.amazonaws.com` and `*.amazonaws.com.cn`
- **WHEN** each covered entry point classifies them
- **THEN** both are verified without opt-in

#### Scenario: BACKENDS-R011.S3 Azure account form, file and memory are verified

- **GIVEN** valid account-form Azure Blob, local-file and memory selections
- **WHEN** each covered entry point opens them with their other opening prerequisites satisfied
- **THEN** each is verified and opens without opt-in

#### Scenario: BACKENDS-R011.S4 Other S3 endpoints are unverified

- **GIVEN** a valid S3 selection with an endpoint on the host `store.example.test`
- **WHEN** each covered entry point classifies it
- **THEN** it is unverified irrespective of bucket, prefix or addressing style

#### Scenario: BACKENDS-R011.S5 Lookalike Amazon hosts are unverified

- **GIVEN** an endpoint outside the verified host suffixes whose hostname or path merely contains `amazonaws.com` or `amazonaws.com.cn`, such as `amazonaws.com.example.test` or `amazonaws.com.cn.example.test`
- **WHEN** it is classified
- **THEN** it remains unverified

#### Scenario: BACKENDS-R011.S6 Consent and use never promote an endpoint

- **GIVEN** a newly encountered valid non-Amazon S3 endpoint
- **WHEN** it is classified repeatedly through library and command-line entry points with and without consent
- **THEN** all report unverified and none promotes it based on consent or previous successful operations

#### Scenario: BACKENDS-R011.S7 Verified is not evidence of access

- **GIVEN** a verified selection but missing credentials, unavailable storage or another operation failure
- **WHEN** the relevant opening or operation is attempted
- **THEN** the failure is reported as it would be without classification, and classification is not presented as evidence of connectivity or permission

### Requirement: BACKENDS-R012 Refuse unverified backends by default

The library and CLI SHALL refuse an unverified backend unless the caller gives explicit consent, using a dedicated error category that library callers can distinguish without parsing its message.

#### Scenario: BACKENDS-R012.S1 Library opening refuses without consent

- **GIVEN** an unverified selection and no library opt-in
- **WHEN** a caller tries `OpenStorage` and `Open`
- **THEN** neither returns a usable store or client and both return the dedicated, programmatically distinguishable unverified-backend error category

#### Scenario: BACKENDS-R012.S2 Commands refuse without consent

- **GIVEN** an unverified selection supplied through either `--backend` or `IPAM_BACKEND` and no opt-in
- **WHEN** an operator runs an ordinary backend-using command
- **THEN** it exits unsuccessfully before performing the requested store operation and explains the opt-in and documentation location

#### Scenario: BACKENDS-R012.S3 Absent or false environment consent refuses

- **GIVEN** an unverified backend with both consent settings absent or with only `IPAM_ALLOW_UNVERIFIED_BACKEND=false`
- **WHEN** an ordinary backend-using command runs
- **THEN** it refuses access before performing the requested store operation

#### Scenario: BACKENDS-R012.S4 Explicit false flag overrides environment consent

- **GIVEN** an unverified backend and `IPAM_ALLOW_UNVERIFIED_BACKEND=true`
- **WHEN** the operator explicitly supplies `--allow-unverified-backend=false`
- **THEN** ordinary access is refused and no requested store operation is performed

### Requirement: BACKENDS-R013 Accept explicit consent from library callers

The library SHALL let callers opt in to an unverified backend when opening storage or a client, and SHALL let them obtain the classification without granting consent, while consent never reclassifies the backend.

#### Scenario: BACKENDS-R013.S1 Library consent opens an unverified backend

- **GIVEN** an unverified selection with its other opening prerequisites satisfied
- **WHEN** a library caller explicitly opts in through `OpenStorage` or `Open`
- **THEN** it obtains a usable store or client and the classification remains unverified

#### Scenario: BACKENDS-R013.S2 Classification is visible without opening

- **GIVEN** verified and unverified selections without opt-in
- **WHEN** a library caller requests their classifications
- **THEN** it can distinguish both outcomes without first successfully opening the unverified backend or parsing a diagnostic message

### Requirement: BACKENDS-R014 Warn once when the CLI uses an unverified backend

The CLI SHALL accept consent through `--allow-unverified-backend` or `IPAM_ALLOW_UNVERIFIED_BACKEND=true`, with an explicit flag value taking precedence, and SHALL then emit exactly one support-risk warning line to stderr per invocation.

#### Scenario: BACKENDS-R014.S1 Flag consent

- **GIVEN** a reachable unverified backend and an otherwise successful command
- **WHEN** an operator supplies `--allow-unverified-backend` with the environment setting absent or false
- **THEN** the command proceeds normally and emits exactly one support-risk warning line to stderr

#### Scenario: BACKENDS-R014.S2 Environment consent

- **GIVEN** a reachable unverified backend, an otherwise successful command and no consent flag
- **WHEN** `IPAM_ALLOW_UNVERIFIED_BACKEND=true` is set
- **THEN** the command proceeds normally and emits exactly one support-risk warning line to stderr

#### Scenario: BACKENDS-R014.S3 Single warning with required content

- **GIVEN** an allowed unverified invocation that opens the backend more than once or requests structured output
- **WHEN** the command runs
- **THEN** it emits only one support-risk warning line to stderr, identifies that conditional creation, replacement and deletion must be enforced, names the opt-in, links to the support documentation and leaves stdout in its requested format

#### Scenario: BACKENDS-R014.S4 Diagnostics disclose no configuration

- **GIVEN** private-looking endpoint, bucket, prefix and credential markers in accepted or rejected configuration
- **WHEN** refusal, warning or classification-check text is produced
- **THEN** no marker or configured URL is echoed
- **AND** the support documentation link remains present in unverified-backend refusal and warning text

### Requirement: BACKENDS-R015 Keep validation and network-free opening under consent

The library SHALL apply URL validation before consent and SHALL classify and open backends with zero network requests and zero diagnostic writes.

#### Scenario: BACKENDS-R015.S1 Consent does not bypass validation

- **GIVEN** a backend URL rejected by URL syntax validation, including prohibited credentials, fragments, paths, query parameters and malformed endpoint values
- **WHEN** a caller supplies any unverified-backend opt-in
- **THEN** it still receives `ErrInvalidArgument` rather than an opened backend

#### Scenario: BACKENDS-R015.S2 Classification and opening are network-free

- **GIVEN** verified and unverified valid selections with and without consent
- **WHEN** classification or either library URL-opening entry point runs
- **THEN** classification and opening issue zero network requests and perform zero diagnostic writes, and any later ordinary or doctor operations are separate from opening

### Requirement: BACKENDS-R016 Report classification in doctor

The CLI doctor command SHALL report a classification check of PASS for verified, WARN for allowed unverified and FAIL for unverified without consent in table and structured output, and SHALL skip write probes for an unverified backend without consent.

#### Scenario: BACKENDS-R016.S1 Verified backend passes

- **GIVEN** a verified backend
- **WHEN** doctor runs
- **THEN** its classification check is PASS in table and structured output, while other checks independently determine the overall result

#### Scenario: BACKENDS-R016.S2 Allowed unverified backend warns

- **GIVEN** an unverified backend and explicit consent
- **WHEN** doctor runs
- **THEN** its classification check is WARN in both output formats and its classification remains unverified
- **AND** with no failed checks the report result is warn and the exit status is 0

#### Scenario: BACKENDS-R016.S3 Unverified backend without consent fails

- **GIVEN** an unverified backend without consent
- **WHEN** doctor runs
- **THEN** its classification check is FAIL in both output formats, the report result is fail and the exit status is 6

#### Scenario: BACKENDS-R016.S4 Read-only checks still run

- **GIVEN** an unverified backend without consent whose read-only checks can otherwise complete
- **WHEN** doctor reports classification FAIL
- **THEN** those checks still run and their results are included

#### Scenario: BACKENDS-R016.S5 Write probes are skipped without consent

- **GIVEN** an unverified backend without consent and readable pools, including pools named in write-permission expectations
- **WHEN** doctor runs in table or structured output mode
- **THEN** it performs zero write-probe operations, reports that those checks were skipped because the backend is unverified and no opt-in was supplied, and continues available read-only checks
- **AND** it retains the classification FAIL, overall fail result and exit status 6 rather than treating a skipped probe as a successful test

### Requirement: BACKENDS-R017 Document the backend support boundary

The project SHALL document in a README "Supported backends" section the verified set, default refusal, both command-line opt-ins, library consent, conditional-write safety risks and the breaking-change migration.

#### Scenario: BACKENDS-R017.S1 Support boundary is documented

- **GIVEN** an operator reading the README Supported backends section
- **WHEN** they compare it with the classification rules
- **THEN** it lists the same support boundary, explains default refusal and both command-line opt-ins, describes library consent, and recommends checking other endpoints with the storage contract suite before accepting the risk

#### Scenario: BACKENDS-R017.S2 Safety guidance is documented

- **GIVEN** an operator reading that section
- **WHEN** they review its safety guidance
- **THEN** it states that conditional creation rejects an existing object and conditional replacement and deletion reject a version mismatch, that ignoring these can corrupt pool and reservation documents under concurrent use, that Amazon S3 is the reference target and only verified S3 service, that doctor cannot prove conditional deletion, and that its write probe can change data on a non-enforcing backend

#### Scenario: BACKENDS-R017.S3 Support links reach one section

- **GIVEN** the backend selection table, endpoint configuration reference, refusal text and support-risk warning
- **WHEN** an operator follows each support link
- **THEN** each reaches the same Supported backends section

#### Scenario: BACKENDS-R017.S4 Changelog explains the breaking change

- **GIVEN** an operator upgrading from a release that allowed custom endpoints by default
- **WHEN** they read the changelog entry
- **THEN** it identifies the breaking default-refusal change and explains how both command-line opt-ins and library consent restore access to unverified stores without claiming to make a store safe

### Requirement: BACKENDS-R018 Create and read objects

Every storage backend SHALL create an absent object with `CreateIfAbsent`, return its bytes and opaque `storage.Version` from `Get`, and reject creation over an existing key with `storage.ErrPreconditionFailed`.

#### Scenario: BACKENDS-R018.S1 Create then read round-trips data and version

- **GIVEN** a key that does not exist
- **WHEN** a caller uses `CreateIfAbsent` and then `Get`
- **THEN** creation succeeds and the read returns the supplied bytes and the same version returned by creation

#### Scenario: BACKENDS-R018.S2 Stored bytes are isolated from caller slices

- **GIVEN** an object created from a caller-owned byte slice
- **WHEN** the caller changes that input slice or a byte slice returned by `Get`
- **THEN** a subsequent read still returns the originally stored bytes

#### Scenario: BACKENDS-R018.S3 Second create fails

- **GIVEN** a key that already exists
- **WHEN** a caller invokes `CreateIfAbsent` for that key
- **THEN** the call fails with an error matching `storage.ErrPreconditionFailed` through `errors.Is`

#### Scenario: BACKENDS-R018.S4 Missing key read fails

- **GIVEN** a key that does not exist
- **WHEN** a caller invokes `Get`
- **THEN** the call fails with an error matching `storage.ErrNotFound` through `errors.Is`

### Requirement: BACKENDS-R019 Replace objects conditionally

Every storage backend SHALL replace an object with `PutIfMatch` only when the supplied version is current, returning the replacement's version, and SHALL never create a missing key through `PutIfMatch`.

#### Scenario: BACKENDS-R019.S1 Replacement with the current version

- **GIVEN** an existing object and its current version
- **WHEN** a caller replaces its bytes with different bytes using `PutIfMatch`
- **THEN** the call succeeds, returns a different version, and a subsequent read returns the replacement bytes and that returned version

#### Scenario: BACKENDS-R019.S2 Stale version is rejected

- **GIVEN** a version superseded by a successful replacement
- **WHEN** a caller supplies that stale version to `PutIfMatch`
- **THEN** the call fails with an error matching `storage.ErrPreconditionFailed`, preserving the current bytes and current version

#### Scenario: BACKENDS-R019.S3 Missing key is not created

- **GIVEN** a key that does not exist
- **WHEN** a caller invokes `PutIfMatch`
- **THEN** the reusable storage contract accepts an error matching either `storage.ErrNotFound` or `storage.ErrPreconditionFailed` and requires that the call does not create the key

### Requirement: BACKENDS-R020 Delete objects conditionally

Every storage backend SHALL delete an object with `DeleteIfMatch` only when the supplied version is current and SHALL never treat the version `"*"` as matching.

#### Scenario: BACKENDS-R020.S1 Delete with the current version

- **GIVEN** an existing object and its current version
- **WHEN** a caller uses `DeleteIfMatch` with that version and then creates the key again
- **THEN** deletion succeeds, the key is not found between deletion and recreation, and recreation returns a version different from the deleted object's version

#### Scenario: BACKENDS-R020.S2 Stale version is rejected

- **GIVEN** a version superseded by a successful replacement
- **WHEN** a caller supplies that stale version to `DeleteIfMatch`
- **THEN** the call fails with an error matching `storage.ErrPreconditionFailed` and the current object remains readable with its current bytes

#### Scenario: BACKENDS-R020.S3 Missing key delete leaves other objects

- **GIVEN** a missing key and another existing object
- **WHEN** a caller invokes `DeleteIfMatch` on the missing key
- **THEN** the reusable storage contract accepts an error matching either `storage.ErrNotFound` or `storage.ErrPreconditionFailed` and requires that the other object remains readable with its original bytes

#### Scenario: BACKENDS-R020.S4 Wildcard version never matches

- **GIVEN** an existing object
- **WHEN** a caller supplies the version `"*"` to `PutIfMatch` or `DeleteIfMatch`
- **THEN** each call fails with an error matching `storage.ErrPreconditionFailed` and a subsequent `Get` returns the original bytes and version

### Requirement: BACKENDS-R021 Serialise concurrent conditional writes

Every storage backend SHALL let exactly one of several concurrent conditional writers on the same key and version succeed, failing the others without losing the winner's result.

#### Scenario: BACKENDS-R021.S1 Concurrent replacements

- **GIVEN** multiple writers holding the same current object version
- **WHEN** they concurrently invoke `PutIfMatch` on that object
- **THEN** exactly one succeeds and every other writer receives an error matching `storage.ErrPreconditionFailed`

#### Scenario: BACKENDS-R021.S2 Concurrent creations

- **GIVEN** a key that does not exist and several writers released together
- **WHEN** they concurrently invoke `CreateIfAbsent` for that key with different bytes
- **THEN** exactly one call succeeds, every other writer receives an error matching `storage.ErrPreconditionFailed`, and a subsequent `Get` returns the winning writer's bytes and the version its creation returned

#### Scenario: BACKENDS-R021.S3 Replacement racing deletion

- **GIVEN** an existing object and its current version
- **WHEN** one caller invokes `PutIfMatch` and another invokes `DeleteIfMatch` concurrently with that version
- **THEN** exactly one call succeeds, a losing `DeleteIfMatch` fails with `storage.ErrPreconditionFailed`, and a losing `PutIfMatch` fails with `storage.ErrNotFound` or `storage.ErrPreconditionFailed` without recreating the key
- **AND** a subsequent `Get` returns the replacement bytes and the version `PutIfMatch` returned if the put won, or fails with `storage.ErrNotFound` if the delete won

### Requirement: BACKENDS-R022 List and address keys literally

Every storage backend SHALL list keys under a prefix in ascending string order with the requested prefix retained, and SHALL address every key exactly as written.

#### Scenario: BACKENDS-R022.S1 List returns matching keys in order

- **GIVEN** stored keys both inside and outside a requested prefix
- **WHEN** a caller invokes `List`
- **THEN** it returns only matching keys in ascending string order, retaining the requested prefix in each returned key

#### Scenario: BACKENDS-R022.S2 Special-character keys round-trip

- **GIVEN** a key that every backend accepts but that contains a space, a nested `/` segment, the characters `%`, `+`, `#`, `&` and `=`, and a non-ASCII letter, for example `pools/a b%2F+#&=é`
- **WHEN** a caller creates it, reads it, replaces it with its current version, lists a prefix of it and deletes it with its current version
- **THEN** every operation addresses the same literal key: `Get` returns the stored bytes and version, `List` returns the key exactly as written and no other key, and after deletion `Get` fails with `storage.ErrNotFound`

### Requirement: BACKENDS-R023 Expose storage sentinels and protection inspection

The storage package SHALL export four distinct error sentinels and an optional `storage.Inspector` that reports versioning, soft delete and hierarchical namespace as `storage.TriState` values.

#### Scenario: BACKENDS-R023.S1 Distinct sentinels

- **GIVEN** the sentinels `storage.ErrNotFound`, `storage.ErrPreconditionFailed`, `storage.ErrAccessDenied` and `storage.ErrUnknownOutcome`
- **WHEN** a caller compares them through `errors.Is`
- **THEN** each matches itself and none matches another sentinel

#### Scenario: BACKENDS-R023.S2 Inspector shape

- **GIVEN** a caller using `storage.Inspector`
- **WHEN** the caller invokes `Inspect(ctx)`
- **THEN** the method returns `(storage.Info, error)`, where `storage.Info` has three independent `storage.TriState` fields named `Versioning`, `SoftDelete` and `HierarchicalNamespace`, and the zero value of `storage.TriState` is `storage.Unknown`

#### Scenario: BACKENDS-R023.S3 TriState strings

- **GIVEN** a `storage.TriState` value
- **WHEN** a caller obtains its string representation
- **THEN** `storage.Yes` becomes `"yes"`, `storage.No` becomes `"no"`, and `storage.Unknown` or any other value becomes `"unknown"`

### Requirement: BACKENDS-R024 Mark contexts for access-propagation retry

The storage package SHALL let callers mark a context with `storage.WithAccessPropagationRetry` and query the mark with `storage.AccessPropagationRetry`, without executing retries itself.

#### Scenario: BACKENDS-R024.S1 Unmarked context

- **GIVEN** a context without an access-propagation retry marker
- **WHEN** a caller queries `storage.AccessPropagationRetry`
- **THEN** the result is false

#### Scenario: BACKENDS-R024.S2 Marked context keeps existing values

- **GIVEN** a context containing an existing value
- **WHEN** a caller derives a context with `storage.WithAccessPropagationRetry`
- **THEN** `storage.AccessPropagationRetry` reports true for the derived context and the existing value remains available

### Requirement: BACKENDS-R025 Provide a reusable backend contract suite

The `storagetest` package SHALL run the storage contract checks as parallel subtests against isolated stores from an implementer's factory, skipping conditional-delete checks only when given a `SkipConditionalDelete` reason.

#### Scenario: BACKENDS-R025.S1 Default suite configuration

- **GIVEN** a factory that returns an isolated store for every invocation
- **WHEN** the implementer calls `storagetest.Run` or `storagetest.RunWithOptions` with zero-valued options
- **THEN** the same contract checks run as parallel subtests, the factory is invoked once per subtest with that subtest's `*testing.T`, and no conditional-delete checks are skipped

#### Scenario: BACKENDS-R025.S2 Skipping conditional deletes for emulators

- **GIVEN** an emulator known to ignore delete conditions and a non-empty `Options.SkipConditionalDelete` reason
- **WHEN** `storagetest.RunWithOptions` runs
- **THEN** the stale-version delete check, the missing-key delete check and the put-versus-delete race check are skipped with a skip message containing that reason, while the current-version delete check still runs

#### Scenario: BACKENDS-R025.S3 Every backend runs the concurrency and key cases

- **GIVEN** the concurrent-creation, put-versus-delete, wildcard-version and special-character-key cases
- **WHEN** each backend's contract test runs (memory and local in the default unit run, S3 and Azure Blob against an in-process fake or a local emulator such as MinIO or Azurite)
- **THEN** every case runs for that backend except the put-versus-delete case when `Options.SkipConditionalDelete` is set
- **AND** no other option skips them, the concurrent cases release their writers with a barrier rather than sleeps, and the unit run makes no real cloud calls

### Requirement: BACKENDS-R026 Provide an isolated in-memory store

The `memory` package SHALL provide a concurrency-safe process-local store from `memory.New` that starts empty and implements the storage contract with in-memory specifics.

#### Scenario: BACKENDS-R026.S1 Stores are independent

- **GIVEN** separately constructed stores returned by `memory.New`
- **WHEN** a caller lists a new store or changes an object in one store
- **THEN** each store starts empty and changes in one store do not change another store's objects

#### Scenario: BACKENDS-R026.S2 Listing with empty or unmatched prefix

- **GIVEN** an in-memory store
- **WHEN** a caller lists with an empty prefix or a prefix matching no keys
- **THEN** the result is respectively all keys in ascending string order or an empty key list, and prefix matching is literal rather than path normalization

#### Scenario: BACKENDS-R026.S3 Missing key writes report not found

- **GIVEN** a missing key in an in-memory store
- **WHEN** a caller invokes `PutIfMatch` or `DeleteIfMatch`
- **THEN** the error matches `storage.ErrNotFound`

#### Scenario: BACKENDS-R026.S4 Canceled context

- **GIVEN** a context that is already canceled or past its deadline
- **WHEN** a caller invokes an in-memory `Get`, `CreateIfAbsent`, `PutIfMatch`, `DeleteIfMatch` or `List`
- **THEN** the call returns an error wrapping the context error, recognizable through `errors.Is`, without performing the requested mutation

#### Scenario: BACKENDS-R026.S5 Any key format and payload accepted

- **GIVEN** a key not yet used in an in-memory store
- **WHEN** a caller creates an object with an empty key, a key containing path-like segments, or a nil or empty payload
- **THEN** the store does not reject the key or payload for its format and a subsequent `Get` of the same literal key succeeds and returns zero-length data for a nil or empty payload

#### Scenario: BACKENDS-R026.S6 Replacement bytes are copied

- **GIVEN** an existing in-memory object and its current version
- **WHEN** a caller replaces it using `PutIfMatch` and then changes the supplied byte slice
- **THEN** the stored replacement bytes are unaffected

#### Scenario: BACKENDS-R026.S7 Identical replacement gets a new version

- **GIVEN** an existing in-memory object and its current version
- **WHEN** a caller replaces it with identical bytes using `PutIfMatch`
- **THEN** the call returns a different version

#### Scenario: BACKENDS-R026.S8 Failed create leaves the original

- **GIVEN** an existing in-memory object
- **WHEN** a second `CreateIfAbsent` for that key fails
- **THEN** the original bytes and version remain unchanged

### Requirement: BACKENDS-R027 Expose in-memory write hook and inspection

The in-memory store SHALL call an optional `BeforeWrite` callback before each conditional write and SHALL report `HierarchicalNamespace: storage.No` from `Inspect` regardless of context.

#### Scenario: BACKENDS-R027.S1 BeforeWrite callback

- **GIVEN** an in-memory store with a `BeforeWrite` callback configured
- **WHEN** a caller attempts `CreateIfAbsent`, `PutIfMatch` or `DeleteIfMatch`
- **THEN** the callback receives the key and respectively `"create"`, `"put"` or `"delete"` before the operation checks its context and write conditions, including on attempts that then fail
- **AND** the callback runs without holding the store's lock, so a blocking callback does not block other operations, and `Get` and `List` do not invoke it

#### Scenario: BACKENDS-R027.S2 Inspection reports no hierarchical namespace

- **GIVEN** an in-memory store used through `storage.Inspector`
- **WHEN** a caller invokes `Inspect`
- **THEN** it succeeds and reports `HierarchicalNamespace: storage.No`

#### Scenario: BACKENDS-R027.S3 Inspection ignores cancellation

- **GIVEN** a canceled context
- **WHEN** a caller invokes the in-memory store's `Inspect`
- **THEN** inspection still succeeds and reports `HierarchicalNamespace: storage.No`

### Requirement: BACKENDS-R028 Open a local directory store

The `local` package SHALL open a store from `local.New` on a local-disk directory, creating missing directories, and SHALL release its directory handle on `Close`.

#### Scenario: BACKENDS-R028.S1 Directory is created

- **GIVEN** a nonempty directory path whose missing directories can be created on a local disk
- **WHEN** a caller invokes `local.New`
- **THEN** the directory is created and a usable store is returned

#### Scenario: BACKENDS-R028.S2 Construction failures

- **GIVEN** an empty directory argument or a filesystem failure while creating or opening the requested directory
- **WHEN** a caller invokes `local.New`
- **THEN** construction fails with an error and no store, and a filesystem creation or opening failure retains its underlying error for `errors.Is` or `errors.As`

#### Scenario: BACKENDS-R028.S3 Lock path is a directory

- **GIVEN** `.lock` is a directory rather than a lock file
- **WHEN** a caller invokes `local.New`
- **THEN** construction returns an error and a nil store

#### Scenario: BACKENDS-R028.S4 Close releases the handle

- **GIVEN** an open store that the caller has finished using
- **WHEN** the caller invokes `Close`
- **THEN** the directory handle is released and any error from closing it is returned
- **AND** the store must not be used afterwards, and on Windows closing releases the handle that otherwise prevents directory deletion

### Requirement: BACKENDS-R029 Store local objects as plain files with content versions

The local store SHALL write each object as a plain file at its key's path, replace it atomically and version it with the 64-character lowercase hexadecimal SHA-256 digest of its bytes.

#### Scenario: BACKENDS-R029.S1 Plain file at the key path

- **GIVEN** an open store and an absent key such as `pools/tenant-a.json`
- **WHEN** the caller creates that object
- **THEN** the file at the corresponding path under the store directory contains exactly the supplied bytes without a backend envelope, and the returned version is the lowercase hexadecimal SHA-256 digest of those bytes

#### Scenario: BACKENDS-R029.S2 Identical content gives the same version

- **GIVEN** an object and its current version
- **WHEN** a caller replaces it with identical bytes
- **THEN** the returned version is identical to the previous version

#### Scenario: BACKENDS-R029.S3 Readers never see partial writes

- **GIVEN** a store on a supported local filesystem
- **WHEN** a caller creates or replaces an object while another caller reads its path
- **THEN** readers do not observe a partially written object, and replacement exposes complete old or complete new content

#### Scenario: BACKENDS-R029.S4 Directory sync is best effort

- **GIVEN** an object has been installed at its destination after its file was synchronized, but the filesystem cannot open or synchronize its containing directory
- **WHEN** the conditional write completes
- **THEN** that directory-synchronization failure does not turn the write into an error

### Requirement: BACKENDS-R030 Coordinate local writers on one host

The local store SHALL serialise conditional writes across goroutines and processes on one host with an operating-system lock on the root `.lock` file, while reads and listings take no lock.

#### Scenario: BACKENDS-R030.S1 Cross-process increments are not lost

- **GIVEN** independent processes using the same store directory and retrying conditional updates rejected with `storage.ErrPreconditionFailed`
- **WHEN** they read and increment the same stored counter
- **THEN** every successful increment is reflected in the final value

#### Scenario: BACKENDS-R030.S2 One concurrent creation wins

- **GIVEN** a fresh directory and concurrent callers creating the same absent key from goroutines or independently opened processes
- **WHEN** they create the key
- **THEN** exactly one creation succeeds and the others fail with `storage.ErrPreconditionFailed`

#### Scenario: BACKENDS-R030.S3 Crashed holder releases the lock

- **GIVEN** a process holds the store lock and then crashes
- **WHEN** another process uses the same directory without deleting or replacing `.lock`
- **THEN** the operating system releases the lock, allowing other callers to proceed

#### Scenario: BACKENDS-R030.S4 Reads ignore the lock

- **GIVEN** an open store with readable objects and a traversable directory whose `.lock` file is held by another caller or cannot be opened or locked
- **WHEN** a caller invokes `Get` or `List`
- **THEN** the read or listing does not acquire or wait for the store lock and does not fail because that lock is held or unavailable

### Requirement: BACKENDS-R031 Tolerate local lock-file churn

The local store SHALL create or reuse `.lock` as needed and SHALL retry lock acquisition against a replaced lock file for at most 100 attempts before failing.

#### Scenario: BACKENDS-R031.S1 Missing or stale lock and temp files

- **GIVEN** a `.lock` file that is absent or contains stale data with no live holder, and pre-existing temporary files
- **WHEN** callers open the store and perform conditional operations
- **THEN** ordinary operations succeed without manually creating or cleaning the lock file, and successful create and replacement calls leave no additional temporary files

#### Scenario: BACKENDS-R031.S2 Replaced lock file is retried

- **GIVEN** the `.lock` file is replaced after it is opened but before the lock is obtained, and replacement stops before the attempt limit
- **WHEN** a caller constructs a store or performs a valid `CreateIfAbsent`, `PutIfMatch` or `DeleteIfMatch`
- **THEN** lock acquisition retries against the current lock file and the call succeeds

#### Scenario: BACKENDS-R031.S3 Acquisition gives up after 100 attempts

- **GIVEN** an outside actor replaces `.lock` on every acquisition attempt
- **WHEN** store construction or a conditional operation exhausts its 100 lock-acquisition attempts
- **THEN** the call returns a non-nil error that does not report a `<nil>` cause, matches no sentinel, and includes its last cause only as text

#### Scenario: BACKENDS-R031.S4 Lock file cannot be opened or locked

- **GIVEN** the `.lock` file cannot be opened or locked for a reason other than absence or a concurrent creation race
- **WHEN** a caller invokes `local.New`, `CreateIfAbsent`, `PutIfMatch` or `DeleteIfMatch`
- **THEN** the call fails using the local filesystem-error mapping, so a permission failure matches `storage.ErrAccessDenied` and preserves its cause
- **AND** failed construction returns no store and a conditional operation does not mutate the object

### Requirement: BACKENDS-R032 Validate local keys

The local store SHALL reject keys that are not safe relative slash-separated paths or that collide with backend files with `local.ErrInvalidKey`.

#### Scenario: BACKENDS-R032.S1 Invalid key forms

- **GIVEN** an empty or absolute key, a key containing a NUL byte, an empty, `.` or `..` segment, a segment beginning with `.ipam-tmp-`, or the exact key `.lock`
- **WHEN** a caller invokes `Get`, `CreateIfAbsent`, `PutIfMatch` or `DeleteIfMatch`
- **THEN** the call fails with an error matching `local.ErrInvalidKey`
- **AND** a nested key such as `tenant-a/.lock` is an ordinary valid key and is returned by `List` when it names an object and matches the prefix

#### Scenario: BACKENDS-R032.S2 Backslash and colon

- **GIVEN** a key containing a backslash or colon
- **WHEN** a caller invokes any of the four key-based object operations
- **THEN** the call fails with `local.ErrInvalidKey` even where the filesystem would permit that spelling

#### Scenario: BACKENDS-R032.S3 Overlong names

- **GIVEN** an object name exceeding the host filesystem's name length
- **WHEN** a caller tries to create it
- **THEN** the call fails with `local.ErrInvalidKey` on Unix hosts reporting `syscall.ENAMETOOLONG`, with the OS error only as text, and with a generic non-sentinel error preserving the OS cause on Windows
- **AND** the backend imposes no separate numeric name-length limit

### Requirement: BACKENDS-R033 Contain local access within the store root

The local store SHALL refuse to read, write or delete through symlinks that leave the store root or have absolute targets, and SHALL never replace an existing symlink on creation.

#### Scenario: BACKENDS-R033.S1 Escaping symlinks

- **GIVEN** a file or directory symlink inside the store that leads outside its root
- **WHEN** a caller reads through that symlink, creates an object through the directory symlink or deletes an outside object through it
- **THEN** the call fails and does not create or delete the outside files
- **AND** directory-symlink read and create calls return an error matching `local.ErrInvalidKey`, and the OS error is included only as text

#### Scenario: BACKENDS-R033.S2 Absolute-target symlinks

- **GIVEN** a file symlink with an absolute target, even one inside the store root
- **WHEN** a caller invokes `Get`, `PutIfMatch` or `DeleteIfMatch` using the symlink's key
- **THEN** the call fails with `local.ErrInvalidKey` and the OS error is included only as text

#### Scenario: BACKENDS-R033.S3 Creating at an existing symlink

- **GIVEN** an existing file symlink, including a dangling link or one whose target escapes the store root
- **WHEN** a caller invokes `CreateIfAbsent` at the symlink's key
- **THEN** the call fails with `storage.ErrPreconditionFailed`, not `local.ErrInvalidKey`, without replacing the link

### Requirement: BACKENDS-R034 List and inspect a local store

The local store SHALL list only ordinary object files and SHALL report unknown versioning and soft delete and no hierarchical namespace from `Inspect`.

#### Scenario: BACKENDS-R034.S1 Backend and symlink entries are omitted

- **GIVEN** ordinary object files alongside a root `.lock` file, files whose basenames begin with `.ipam-tmp-`, and symlinks to files or directories
- **WHEN** a caller lists the store with an empty prefix
- **THEN** the result includes the ordinary files and omits the lock, temporary and symlink entries, including objects reachable only through a symlinked directory

#### Scenario: BACKENDS-R034.S2 Other non-regular entries are omitted

- **GIVEN** a non-regular filesystem entry other than a directory or symlink under the store root
- **WHEN** a caller lists the store
- **THEN** that entry is omitted from the returned keys

#### Scenario: BACKENDS-R034.S3 Inspection report

- **GIVEN** a local store used through `storage.Inspector`
- **WHEN** a caller invokes `Inspect`
- **THEN** the report has `Versioning: storage.Unknown`, `SoftDelete: storage.Unknown` and `HierarchicalNamespace: storage.No`, with no error

### Requirement: BACKENDS-R035 Map local filesystem and context errors

The local store SHALL map missing-path and permission errors to `storage.ErrNotFound` and `storage.ErrAccessDenied` while preserving the filesystem cause, and SHALL return context errors before doing work.

#### Scenario: BACKENDS-R035.S1 Permission denied

- **GIVEN** an existing object beneath a directory that the process lacks permission to access
- **WHEN** a caller invokes `Get`
- **THEN** the call fails with an error matching `storage.ErrAccessDenied`

#### Scenario: BACKENDS-R035.S2 Filesystem errors keep their cause

- **GIVEN** a filesystem error while accessing an object or traversing the store, other than an escaping path or a Unix overlong name
- **WHEN** the operation fails
- **THEN** its error preserves the underlying filesystem cause, missing-path and permission errors also match `storage.ErrNotFound` and `storage.ErrAccessDenied`, and other errors are wrapped without either sentinel

#### Scenario: BACKENDS-R035.S3 Canceled context

- **GIVEN** a valid key where required and a context already canceled or past its deadline
- **WHEN** a caller starts `Get`, `CreateIfAbsent`, `PutIfMatch`, `DeleteIfMatch` or `List`
- **THEN** the call returns the context error before the read, mutation or traversal, while an invalid key is reported as `local.ErrInvalidKey` first
- **AND** if the context ends during `List`, traversal stops at the next check after an ordinary object file and the error wraps the context error for `errors.Is`

### Requirement: BACKENDS-R036 Construct the S3 backend

The `s3` package SHALL construct a backend from a bucket, optional prefix, region, endpoint and path-style setting using the AWS SDK default configuration and credential chain, without network calls.

#### Scenario: BACKENDS-R036.S1 Bucket is required

- **GIVEN** a configuration without a bucket name
- **WHEN** a caller constructs the backend with `New`
- **THEN** construction fails

#### Scenario: BACKENDS-R036.S2 Explicit region wins

- **GIVEN** an explicit `Region` and a different region in `AWS_REGION` or shared configuration
- **WHEN** a caller constructs the backend
- **THEN** the explicit `Region` takes precedence

#### Scenario: BACKENDS-R036.S3 SDK region is used when unset

- **GIVEN** `Region` unset and a region available through the AWS SDK environment or shared configuration
- **WHEN** a caller constructs the backend
- **THEN** the backend uses that SDK-provided region

#### Scenario: BACKENDS-R036.S4 No region fails without metadata lookup

- **GIVEN** neither `Region` nor the AWS SDK environment or shared configuration supplies a region
- **WHEN** a caller constructs the backend
- **THEN** `New` fails without looking up a region through instance metadata

#### Scenario: BACKENDS-R036.S5 SDK credential chain

- **GIVEN** a caller constructing the backend
- **WHEN** AWS configuration and credentials are selected
- **THEN** the backend uses the AWS SDK default configuration and credential chain, with no backend-specific credential fields

#### Scenario: BACKENDS-R036.S6 Construction is network-free

- **GIVEN** a caller constructing the backend
- **WHEN** `New` runs
- **THEN** construction makes no network calls, and an AWS configuration-loading failure is returned with its underlying error preserved

### Requirement: BACKENDS-R037 Address S3 objects under the prefix

The S3 backend SHALL address each key beneath the configured prefix with surrounding slashes removed, honouring a custom endpoint and path-style addressing.

#### Scenario: BACKENDS-R037.S1 Custom endpoint with path style

- **GIVEN** a custom S3-compatible endpoint and `UsePathStyle` enabled
- **WHEN** a caller performs an object operation
- **THEN** the request reaches that endpoint with the bucket in the URL path

#### Scenario: BACKENDS-R037.S2 Prefix normalisation

- **GIVEN** a configured key prefix of `root`, `root/` or `/root/`
- **WHEN** a caller reads key `k`
- **THEN** the request addresses `root/k` inside the configured bucket

#### Scenario: BACKENDS-R037.S3 Empty or all-slash prefix

- **GIVEN** a configured prefix that is empty or consists only of `/` characters
- **WHEN** the caller addresses key `k` or lists objects
- **THEN** `k` addresses the bucket-root key `k` without an added leading separator, and `List` strips nothing from returned keys

### Requirement: BACKENDS-R038 Send S3 conditional requests

The S3 backend SHALL use the S3 ETag verbatim as the object version and send `If-None-Match: *` for creation and the version in `If-Match` for replacement and deletion.

#### Scenario: BACKENDS-R038.S1 Get returns the ETag verbatim

- **GIVEN** an object response containing bytes and an ETag
- **WHEN** a caller invokes `Get`
- **THEN** it receives those bytes and the ETag verbatim, including its quotation marks, and the request has no conditional-read headers

#### Scenario: BACKENDS-R038.S2 Create sends If-None-Match

- **GIVEN** a caller creating an object
- **WHEN** `CreateIfAbsent` succeeds
- **THEN** the backend sends the data in a PUT with `If-None-Match: *` and no `If-Match`, and returns the response ETag verbatim

#### Scenario: BACKENDS-R038.S3 Replace sends If-Match

- **GIVEN** a caller replacing an object with a nonempty version
- **WHEN** `PutIfMatch` succeeds
- **THEN** the backend sends the data in a PUT with that version verbatim in `If-Match` and no `If-None-Match`, and returns the response ETag verbatim

#### Scenario: BACKENDS-R038.S4 Delete sends If-Match

- **GIVEN** a caller deleting an object with a nonempty version
- **WHEN** `DeleteIfMatch` succeeds
- **THEN** the backend sends one DELETE request with that version verbatim in `If-Match` and no `If-None-Match`

#### Scenario: BACKENDS-R038.S5 Empty version is rejected locally

- **GIVEN** an empty version
- **WHEN** a caller invokes `PutIfMatch` or `DeleteIfMatch`
- **THEN** the operation returns `storage.ErrPreconditionFailed`, not `storage.ErrUnknownOutcome`, without sending a request

#### Scenario: BACKENDS-R038.S6 Uploads are labelled JSON

- **GIVEN** a caller uploading bytes through create or replacement
- **WHEN** the backend prepares the upload
- **THEN** it labels the content `application/json` without validating that the bytes are JSON

#### Scenario: BACKENDS-R038.S7 Checksums with a custom endpoint

- **GIVEN** a caller configures a custom `Endpoint`
- **WHEN** the backend uploads an object or receives an object response
- **THEN** uploads send the body without optional SDK checksum headers or trailers and checksums are calculated and validated only when the operation requires them, while without a custom endpoint the AWS SDK default checksum behaviour applies

### Requirement: BACKENDS-R039 List S3 objects completely

The S3 backend SHALL list every key under the combined configured and requested prefix through all ListObjectsV2 pages, sorted and with only the configured prefix stripped, or return an error and no keys.

#### Scenario: BACKENDS-R039.S1 Paginated sorted listing

- **GIVEN** a configured prefix and a requested list prefix with results spread across multiple S3 pages
- **WHEN** the caller invokes `List`
- **THEN** the backend requests their concatenated prefix through ListObjectsV2 without a delimiter, follows continuation tokens, and returns all keys at any depth in sorted order with only the configured prefix stripped

#### Scenario: BACKENDS-R039.S2 Page failure returns no partial list

- **GIVEN** listing fails while fetching a page
- **WHEN** `List` returns
- **THEN** it returns the classified error and no partial list of keys

### Requirement: BACKENDS-R040 Map S3 errors to storage sentinels

The S3 backend SHALL map definite S3 failures to the storage sentinels while preserving the SDK error, and SHALL pass through errors outside those mappings.

#### Scenario: BACKENDS-R040.S1 Definite condition failures

- **GIVEN** a conditional write's first attempt receives HTTP 412 PreconditionFailed or HTTP 409 ConditionalRequestConflict
- **WHEN** the operation returns
- **THEN** it reports `storage.ErrPreconditionFailed`, not `storage.ErrUnknownOutcome`, without retrying, and preserves the SDK error

#### Scenario: BACKENDS-R040.S2 NoSuchKey

- **GIVEN** a read, replacement or delete receives HTTP 404 NoSuchKey
- **WHEN** the operation returns
- **THEN** it reports `storage.ErrNotFound`, not `storage.ErrUnknownOutcome`, after one request and preserves the SDK error

#### Scenario: BACKENDS-R040.S3 Missing bucket passes through

- **GIVEN** an S3 operation receives NoSuchBucket
- **WHEN** it returns
- **THEN** the SDK missing-bucket error remains inspectable and is not translated into any storage sentinel

#### Scenario: BACKENDS-R040.S4 Fallback mappings

- **GIVEN** S3 returns SDK error code `NotFound`, or an otherwise-unclassified HTTP 404, 412 or 403 response, and no write attempt may have applied
- **WHEN** the backend classifies the failure
- **THEN** it maps these to `storage.ErrNotFound`, `storage.ErrNotFound`, `storage.ErrPreconditionFailed` or `storage.ErrAccessDenied` respectively, preserving the underlying error
- **AND** errors outside these mappings pass through

#### Scenario: BACKENDS-R040.S5 Any 403 is access denied

- **GIVEN** an object read, create, replacement, delete or list receives HTTP 403 and no earlier write attempt may have applied
- **WHEN** the operation returns
- **THEN** it reports `storage.ErrAccessDenied` with the SDK error preserved regardless of the SDK error code, including invalid-key, signature and clock-skew errors, unless the NoSuchBucket or fallback mappings take precedence

#### Scenario: BACKENDS-R040.S6 Missing ETag

- **GIVEN** a successful response lacks an ETag
- **WHEN** the response is from `Get`, or from create or replacement
- **THEN** `Get` fails with a missing-ETag error rather than `storage.ErrNotFound`, and create or replacement reports `storage.ErrUnknownOutcome`

#### Scenario: BACKENDS-R040.S7 Unreadable body

- **GIVEN** an object response body cannot be read completely
- **WHEN** the caller invokes `Get`
- **THEN** the call returns no data or version and an error preserving the body-read failure

### Requirement: BACKENDS-R041 Report uncertain S3 writes

The S3 backend SHALL report `storage.ErrUnknownOutcome` exactly when a conditional write may have been applied but its result cannot be established, classifying each write from its own attempts.

#### Scenario: BACKENDS-R041.S1 Sent request with lost result

- **GIVEN** a create, replacement or delete request has reached the server
- **WHEN** the server hangs beyond the caller's deadline, resets the connection after receiving the request, or keeps returning server errors until retries end
- **THEN** the operation reports `storage.ErrUnknownOutcome`
- **AND** without access-propagation mode or an SDK retry override, persistent HTTP 500 or HTTP 408 failures allow at most 3 attempts per conditional write

#### Scenario: BACKENDS-R041.S2 Condition failure after a possibly applied attempt

- **GIVEN** a conditional write first experiences a connection reset after sending, HTTP 408, HTTP 500 or HTTP 503, and its retry receives HTTP 412 or HTTP 409 ConditionalRequestConflict
- **WHEN** the operation returns
- **THEN** it reports only `storage.ErrUnknownOutcome` rather than `storage.ErrPreconditionFailed` and preserves the final SDK error

#### Scenario: BACKENDS-R041.S3 Pre-send failures are not uncertain

- **GIVEN** a conditional write fails before sending because DNS lookup, connection establishment or the TLS handshake fails
- **WHEN** the operation returns
- **THEN** it returns an error without `storage.ErrUnknownOutcome`

#### Scenario: BACKENDS-R041.S4 Canceled context

- **GIVEN** a context that is already canceled and a conditional write with otherwise valid arguments
- **WHEN** the caller invokes create, replacement or delete
- **THEN** it receives `context.Canceled` directly, without wrapping, and no request is sent

#### Scenario: BACKENDS-R041.S5 Reads are never uncertain

- **GIVEN** a read receives server errors until retries end
- **WHEN** `Get` returns
- **THEN** it returns an error without `storage.ErrUnknownOutcome`

#### Scenario: BACKENDS-R041.S6 Per-write classification on a shared store

- **GIVEN** callers share one backend instance for concurrent conditional writes, some receiving HTTP 500 then HTTP 412 and others HTTP 412 on their first attempt
- **WHEN** the writes return
- **THEN** the former report only `storage.ErrUnknownOutcome` and the latter only `storage.ErrPreconditionFailed`

#### Scenario: BACKENDS-R041.S7 Later success wins

- **GIVEN** an earlier attempt of a conditional write may have applied but a later retry succeeds
- **WHEN** the operation returns
- **THEN** it returns success rather than `storage.ErrUnknownOutcome`, with the response ETag still required for create and replacement

### Requirement: BACKENDS-R042 Retry S3 access denials only on request

The S3 backend SHALL fail HTTP 403 AccessDenied after one request by default and, for a context marked with `storage.WithAccessPropagationRetry`, SHALL retry AccessDenied and the SDK default retryable errors up to 10 attempts per SDK operation with each backoff capped at 30 seconds.

#### Scenario: BACKENDS-R042.S1 No retry without the mark

- **GIVEN** an operation receives HTTP 403 AccessDenied and its context does not opt into access-propagation retries
- **WHEN** the operation returns
- **THEN** it reports `storage.ErrAccessDenied` after one request, without `storage.ErrUnknownOutcome`, and preserves the SDK error

#### Scenario: BACKENDS-R042.S2 Retry succeeds after propagation

- **GIVEN** a marked context and an operation receiving two AccessDenied responses followed by success
- **WHEN** the caller reads, creates, replaces or deletes an object
- **THEN** the operation retries the denied requests and succeeds on the third request

#### Scenario: BACKENDS-R042.S3 Persistent denial for list and inspect

- **GIVEN** a marked context
- **WHEN** the caller lists objects or inspects bucket versioning and S3 keeps returning HTTP 403 with SDK error code `AccessDenied`
- **THEN** the operation retries up to 10 attempts, and then `List` reports `storage.ErrAccessDenied` while `Inspect` succeeds with unknown versioning
- **AND** each call uses a fresh standard retryer with this limit, replacing SDK retry settings from the environment or shared configuration such as `AWS_MAX_ATTEMPTS` and `retry_mode`

#### Scenario: BACKENDS-R042.S4 Condition failures are not retried

- **GIVEN** access-propagation retries enabled and an object replacement receiving HTTP 412 PreconditionFailed on its first attempt
- **WHEN** the operation returns
- **THEN** it reports `storage.ErrPreconditionFailed` after one request

#### Scenario: BACKENDS-R042.S5 Other 403 codes are not retried

- **GIVEN** a marked context and an HTTP 403 response whose SDK error code is neither `AccessDenied` nor retryable under the SDK default rules
- **WHEN** the caller reads, creates, replaces, deletes or lists objects
- **THEN** the response is not retried and the operation fails after one request with `storage.ErrAccessDenied`, unless the NoSuchBucket or fallback mappings take precedence

### Requirement: BACKENDS-R043 Inspect S3 bucket versioning

The S3 backend SHALL report bucket versioning from a read-only bucket-versioning query, with soft delete and hierarchical namespace always `storage.No`.

#### Scenario: BACKENDS-R043.S1 Versioning states

- **GIVEN** an enabled, suspended or never-enabled bucket-versioning configuration
- **WHEN** the caller invokes `Inspect`
- **THEN** versioning is respectively `storage.Yes`, `storage.No` or `storage.No`, soft delete and hierarchical namespace are `storage.No`, and inspection writes no objects

#### Scenario: BACKENDS-R043.S2 Denied inspection is unknown

- **GIVEN** bucket-versioning inspection receives any HTTP 403 response not covered by the NoSuchBucket or fallback mappings
- **WHEN** `Inspect` returns after any applicable retries
- **THEN** it succeeds with unknown versioning and reports soft delete and hierarchical namespace as `storage.No`

#### Scenario: BACKENDS-R043.S3 Other inspection failures

- **GIVEN** bucket-versioning inspection fails for a reason other than denied access
- **WHEN** `Inspect` returns
- **THEN** it returns an error rather than a successful unknown-state report

### Requirement: BACKENDS-R044 Load Azure authentication settings

The `azblob` package SHALL build an `AuthConfig` from the supported environment variables with `AuthConfigFromEnv` and combine configurations with `Merge`.

#### Scenario: BACKENDS-R044.S1 Primary ARM variables

- **GIVEN** authentication settings in `ARM_TENANT_ID`, `ARM_CLIENT_ID`, `ARM_CLIENT_ID_FILE_PATH`, `ARM_CLIENT_SECRET`, `ARM_CLIENT_SECRET_FILE_PATH`, `ARM_CLIENT_CERTIFICATE`, `ARM_CLIENT_CERTIFICATE_PATH`, `ARM_CLIENT_CERTIFICATE_PASSWORD`, `ARM_OIDC_TOKEN`, `ARM_OIDC_TOKEN_FILE_PATH`, `ARM_OIDC_REQUEST_TOKEN`, `ARM_OIDC_REQUEST_URL` and `ARM_ADO_PIPELINE_SERVICE_CONNECTION_ID`
- **WHEN** a caller calls `AuthConfigFromEnv`
- **THEN** the returned configuration contains the corresponding tenant, client, secret, certificate and OIDC settings

#### Scenario: BACKENDS-R044.S2 OIDC variable precedence

- **GIVEN** more than one supported environment variable for an OIDC setting
- **WHEN** a caller calls `AuthConfigFromEnv`
- **THEN** the first nonempty value wins in these orders: token file `ARM_OIDC_TOKEN_FILE_PATH` then `AZURE_FEDERATED_TOKEN_FILE`; request token `ARM_OIDC_REQUEST_TOKEN` then `ACTIONS_ID_TOKEN_REQUEST_TOKEN` then `SYSTEM_ACCESSTOKEN`; request URL `ARM_OIDC_REQUEST_URL` then `ACTIONS_ID_TOKEN_REQUEST_URL` then `SYSTEM_OIDCREQUESTURI`; service connection `ARM_ADO_PIPELINE_SERVICE_CONNECTION_ID` then `ARM_OIDC_AZURE_SERVICE_CONNECTION_ID` then `AZURESUBSCRIPTION_SERVICE_CONNECTION_ID`

#### Scenario: BACKENDS-R044.S3 Source flag defaults

- **GIVEN** unset `ARM_USE_OIDC`, `ARM_USE_MSI`, `ARM_USE_CLI` and `ARM_USE_AKS_WORKLOAD_IDENTITY` flags
- **WHEN** a caller loads settings from the environment or calls `AuthConfig.Credential` with a zero-value configuration
- **THEN** Azure CLI authentication defaults to enabled and OIDC, managed identity and AKS workload identity default to disabled

#### Scenario: BACKENDS-R044.S4 Only exact true enables a flag

- **GIVEN** a nonempty authentication-source environment flag
- **WHEN** `AuthConfigFromEnv` reads it
- **THEN** only the exact value `true` enables that flag, and other values such as `TRUE` and `1` disable it

#### Scenario: BACKENDS-R044.S5 Merge precedence

- **GIVEN** a base authentication configuration and an override
- **WHEN** the caller calls `Merge`
- **THEN** nonempty override strings and explicitly supplied boolean flags, including false, replace the base values, and unset override fields keep their base values

### Requirement: BACKENDS-R045 Select Azure credential sources

`AuthConfig.Credential` SHALL configure only the client-secret, client-certificate, OIDC, managed-identity, Azure CLI and AKS workload-identity sources that are enabled and have their required material, and SHALL fail with `azblob.ErrInvalidArgument` when no usable source remains.

#### Scenario: BACKENDS-R045.S1 Secret and certificate sources

- **GIVEN** a client secret or secret-file path, or an inline certificate or certificate-file path
- **WHEN** a caller calls `AuthConfig.Credential`
- **THEN** the credential uses the corresponding secret or certificate source with the configured material, client-ID file and certificate password where supplied

#### Scenario: BACKENDS-R045.S2 OIDC sources need enabling and material

- **GIVEN** OIDC material
- **WHEN** a caller calls `AuthConfig.Credential`
- **THEN** OIDC token, token-file and token-request sources are configured only when OIDC is enabled and their material is present, apart from the AKS token file, and enabling OIDC without material configures no OIDC source

#### Scenario: BACKENDS-R045.S3 OIDC request through a service connection

- **GIVEN** OIDC enabled with an OIDC request token and Azure service-connection ID but no request URL
- **WHEN** a caller calls `AuthConfig.Credential`
- **THEN** the credential has an OIDC token-request source using that service connection

#### Scenario: BACKENDS-R045.S4 Managed identity only

- **GIVEN** managed identity enabled and Azure CLI disabled
- **WHEN** a caller calls `AuthConfig.Credential`
- **THEN** the credential uses managed identity with the supplied client ID and has no Azure CLI source

#### Scenario: BACKENDS-R045.S5 AKS workload identity

- **GIVEN** AKS workload identity enabled, no explicit client ID, and the AKS `AZURE_CLIENT_ID`, `AZURE_TENANT_ID` and federated token-file settings available
- **WHEN** a caller calls `AuthConfig.Credential`
- **THEN** the credential uses the AKS client and tenant and the token-file source even without general OIDC enabled

#### Scenario: BACKENDS-R045.S6 Explicit client ID beats AKS

- **GIVEN** AKS workload identity enabled with both an explicit client ID and an AKS environment client ID
- **WHEN** a caller calls `AuthConfig.Credential`
- **THEN** the credential uses the explicit client ID

#### Scenario: BACKENDS-R045.S7 No usable source

- **GIVEN** Azure CLI disabled and no usable authentication source enabled
- **WHEN** a caller calls `AuthConfig.Credential`
- **THEN** it fails with `azblob.ErrInvalidArgument`

#### Scenario: BACKENDS-R045.S8 AKS tenant mismatch

- **GIVEN** AKS workload identity enabled and an explicit tenant ID that disagrees with the AKS tenant ID
- **WHEN** a caller calls `AuthConfig.Credential`
- **THEN** construction fails with `azblob.ErrInvalidArgument`

#### Scenario: BACKENDS-R045.S9 Underlying credential rejection

- **GIVEN** settings that pass source selection but that credential construction rejects
- **WHEN** `AuthConfig.Credential` returns
- **THEN** it returns a contextual error preserving the underlying error that does not match `azblob.ErrInvalidArgument`

### Requirement: BACKENDS-R046 Construct the Azure Blob backend

The `azblob` package SHALL construct a backend for an existing container from an HTTPS account URL and token credential without network requests, rejecting invalid configuration with `azblob.ErrInvalidArgument` and never creating or deleting the container.

#### Scenario: BACKENDS-R046.S1 Construction is network-free

- **GIVEN** a valid backend configuration and a valid managed-identity authentication configuration
- **WHEN** a caller constructs the credential and calls `New`
- **THEN** construction succeeds without sending a network request

#### Scenario: BACKENDS-R046.S2 Invalid configuration

- **GIVEN** a missing container, a missing token credential without an emulator connection string, or a token-credential account URL that is empty, lacks a scheme, uses plain HTTP or carries a SAS query
- **WHEN** a caller calls `New`
- **THEN** construction fails with `azblob.ErrInvalidArgument` before sending any request

#### Scenario: BACKENDS-R046.S3 Malformed account URL

- **GIVEN** a token-credential account URL that cannot be parsed, has no host or contains a fragment or user information
- **WHEN** a caller calls `New`
- **THEN** it is rejected with `azblob.ErrInvalidArgument`

#### Scenario: BACKENDS-R046.S4 Token credential beats connection string

- **GIVEN** both an explicit token credential and `AZURE_STORAGE_CONNECTION_STRING`
- **WHEN** a caller calls `New`
- **THEN** the token-credential configuration is used and the connection string is not consulted

#### Scenario: BACKENDS-R046.S5 Container is not provisioned

- **GIVEN** a caller selects a container
- **WHEN** the backend is constructed or used for document operations
- **THEN** it does not create or delete the container

### Requirement: BACKENDS-R047 Restrict Azure shared keys to a loopback emulator

The Azure Blob backend SHALL accept `AZURE_STORAGE_CONNECTION_STRING` shared-key authentication only for the published Azurite development account and key at an explicit loopback `BlobEndpoint`, rejecting anything else with `azblob.ErrInvalidArgument` before any request.

#### Scenario: BACKENDS-R047.S1 Only the development account

- **GIVEN** no explicit token credential
- **WHEN** a caller constructs the backend using `AZURE_STORAGE_CONNECTION_STRING`
- **THEN** shared-key authentication is accepted only with the published Azurite development account name and key and an explicit permitted loopback `BlobEndpoint`, and real-account names or other keys are rejected with `azblob.ErrInvalidArgument`

#### Scenario: BACKENDS-R047.S2 Only loopback hosts

- **GIVEN** an emulator connection string and no token credential
- **WHEN** a caller calls `New`
- **THEN** only HTTP or HTTPS with lowercase `localhost`, an IPv4 address in `127.0.0.0/8` or IPv6 `::1` is accepted
- **AND** non-loopback hosts, lookalike hostnames, uppercase `LOCALHOST`, IPv4-mapped IPv6 loopback, unspecified addresses and user information are rejected with `azblob.ErrInvalidArgument`

#### Scenario: BACKENDS-R047.S3 Malformed connection strings

- **GIVEN** a malformed emulator connection string
- **WHEN** a caller calls `New`
- **THEN** duplicate keys, known keys with different casing or surrounding whitespace, absent explicit blob endpoints, SAS authentication with or without the development key, empty middle segments, trailing whitespace segments and `UseDevelopmentStorage` shorthand are rejected with `azblob.ErrInvalidArgument` without sending a request

#### Scenario: BACKENDS-R047.S4 Disagreeing or resolved non-loopback endpoint

- **GIVEN** a connection-string configuration with a disagreeing explicit account URL, or a connection string that the Azure client resolves to a non-loopback endpoint
- **WHEN** a caller calls `New`
- **THEN** construction fails with `azblob.ErrInvalidArgument` without sending a request

### Requirement: BACKENDS-R048 Read and write Azure blobs conditionally

The Azure Blob backend SHALL use the blob ETag verbatim as the version, send `If-None-Match: *` on creation and the exact ETag in `If-Match` on replacement and deletion, and address keys beneath the configured prefix.

#### Scenario: BACKENDS-R048.S1 Get returns body and ETag

- **GIVEN** a readable blob with an ETag
- **WHEN** a caller calls `Get`
- **THEN** the backend returns its body and ETag unchanged, including the quotation marks

#### Scenario: BACKENDS-R048.S2 Create uses If-None-Match

- **GIVEN** a key and document bytes
- **WHEN** a caller calls `CreateIfAbsent`
- **THEN** the write uses `If-None-Match: *`, sends the bytes and returns the response ETag unchanged, and creation over an existing blob fails with `storage.ErrPreconditionFailed`

#### Scenario: BACKENDS-R048.S3 Replace uses If-Match

- **GIVEN** a blob version and replacement bytes
- **WHEN** a caller calls `PutIfMatch`
- **THEN** the write uses that exact ETag in `If-Match` and returns the response ETag, and a stale ETag fails with `storage.ErrPreconditionFailed`

#### Scenario: BACKENDS-R048.S4 Delete uses If-Match

- **GIVEN** a blob version
- **WHEN** a caller calls `DeleteIfMatch`
- **THEN** the delete uses that exact ETag in `If-Match`, and a stale ETag fails with `storage.ErrPreconditionFailed`

#### Scenario: BACKENDS-R048.S5 Empty or wildcard version

- **GIVEN** an empty version or the wildcard `*`
- **WHEN** a caller calls `PutIfMatch` or `DeleteIfMatch`
- **THEN** the call fails with `storage.ErrPreconditionFailed` without sending a request

#### Scenario: BACKENDS-R048.S6 Prefix joining

- **GIVEN** a configured backend prefix with leading or trailing slashes and a relative key without a leading slash
- **WHEN** the backend addresses that key
- **THEN** surrounding prefix slashes are removed and exactly one slash separates a nonempty prefix from the key, while an empty or all-slash prefix adds nothing

#### Scenario: BACKENDS-R048.S7 Missing ETag on read

- **GIVEN** an otherwise successful read response without an ETag
- **WHEN** `Get` completes
- **THEN** it returns an error instead of a document version

#### Scenario: BACKENDS-R048.S8 Body read failure

- **GIVEN** downloading a blob's body fails while reading or closing it
- **WHEN** `Get` completes
- **THEN** it returns an error retaining the read or close failure and no document bytes or version

### Requirement: BACKENDS-R049 List Azure blobs completely

The Azure Blob backend SHALL list keys through every listing page under the combined backend and requested prefix, sorted with only the backend prefix removed, or return an error and no keys.

#### Scenario: BACKENDS-R049.S1 Paginated sorted listing

- **GIVEN** a configured backend prefix and multiple Azure listing pages
- **WHEN** a caller lists a key prefix
- **THEN** the listing request includes both prefixes, all pages are included, and the returned keys are sorted with only the backend prefix removed

#### Scenario: BACKENDS-R049.S2 Page failure returns no partial list

- **GIVEN** an Azure listing page fails, including after earlier successful pages
- **WHEN** `List` completes
- **THEN** it returns an error and no partial key list

### Requirement: BACKENDS-R050 Map Azure errors to storage sentinels

The Azure Blob backend SHALL map definite Azure error responses to `storage.ErrNotFound`, `storage.ErrPreconditionFailed` and `storage.ErrAccessDenied` without also reporting an unknown outcome.

#### Scenario: BACKENDS-R050.S1 Error codes

- **GIVEN** a definitive Azure error response
- **WHEN** a storage operation returns an error
- **THEN** `BlobNotFound` matches `storage.ErrNotFound`, `ConditionNotMet` or `BlobAlreadyExists` matches `storage.ErrPreconditionFailed`, and HTTP 403 with `AuthorizationPermissionMismatch` or `AuthorizationFailure` matches `storage.ErrAccessDenied`, none also matching `storage.ErrUnknownOutcome`

#### Scenario: BACKENDS-R050.S2 Status fallbacks

- **GIVEN** a definitive Azure error response without a `BlobNotFound`, `ConditionNotMet` or `BlobAlreadyExists` code
- **WHEN** a storage operation returns an error
- **THEN** HTTP 412 matches `storage.ErrPreconditionFailed` even without an error code, and HTTP 403 matches `storage.ErrAccessDenied` even with another code such as `AuthenticationFailed`

#### Scenario: BACKENDS-R050.S3 Missing container is not a missing object

- **GIVEN** Azure reports `ContainerNotFound`
- **WHEN** a caller calls `Get`
- **THEN** it returns an error that does not match `storage.ErrNotFound`

### Requirement: BACKENDS-R051 Retry Azure requests within limits

The Azure Blob backend SHALL retry transient failures with at most 10 retries after the first attempt, a 2-second retry delay, a 30-second maximum delay and a 60-second per-attempt timeout, using conditional requests and no blob leases.

#### Scenario: BACKENDS-R051.S1 Transient failures are retried

- **GIVEN** a retryable transport error or an HTTP 408, 429, 500, 502, 503 or 504 response
- **WHEN** a caller makes a storage request that encounters it
- **THEN** the request receives additional attempts while the retry limits and the caller's context permit, and a successful response or HTTP 501 receives no further attempt

#### Scenario: BACKENDS-R051.S2 Access-propagation retries

- **GIVEN** HTTP 403 with `AuthorizationPermissionMismatch` or `AuthorizationFailure`
- **WHEN** a caller makes a storage request with a context marked by `storage.WithAccessPropagationRetry`
- **THEN** the request receives further attempts while limits and the context permit
- **AND** without the mark it receives one attempt, and `AuthenticationFailed` or a missing error code receives one attempt even with the mark

#### Scenario: BACKENDS-R051.S3 Definite responses are not retried

- **GIVEN** a storage request that receives HTTP 404, 409 or 412
- **WHEN** the operation completes
- **THEN** that response causes no further attempt, even with access-propagation retry enabled, and a direct precondition failure remains a definite `storage.ErrPreconditionFailed`

### Requirement: BACKENDS-R052 Report uncertain Azure writes

The Azure Blob backend SHALL report `storage.ErrUnknownOutcome` for a conditional create, replacement or delete that may have reached Azure but has no established result, and SHALL not report it for failures before sending.

#### Scenario: BACKENDS-R052.S1 Hangs and final server errors

- **GIVEN** a create, replacement or delete that may have reached Azure
- **WHEN** the server hangs past an attempt timeout or the operation ends after HTTP 5xx responses
- **THEN** the failed operation matches `storage.ErrUnknownOutcome`

#### Scenario: BACKENDS-R052.S2 Condition failure after a server error

- **GIVEN** an earlier replacement attempt received HTTP 500 and a later attempt receives HTTP 412
- **WHEN** the replacement fails
- **THEN** its error matches `storage.ErrUnknownOutcome` and not a definite `storage.ErrPreconditionFailed`

#### Scenario: BACKENDS-R052.S3 HTTP 408 or post-header failures

- **GIVEN** a conditional write attempt receives HTTP 408, or a traced transport fails after request headers were written, where a traced transport is a nil `Config.Transport` or an `*http.Client` whose `Transport` is nil or an `*http.Transport`
- **WHEN** the operation fails
- **THEN** the error matches `storage.ErrUnknownOutcome`

#### Scenario: BACKENDS-R052.S4 Untraced unexpected EOF

- **GIVEN** an untraced transport, meaning any other `policy.Transporter`, returns `io.ErrUnexpectedEOF`
- **WHEN** a conditional write fails
- **THEN** the result matches `storage.ErrUnknownOutcome`

#### Scenario: BACKENDS-R052.S5 Token or connection failures before sending

- **GIVEN** token acquisition fails or a traced transport cannot establish the connection or complete its TLS handshake
- **WHEN** a caller attempts a conditional create, replacement or delete
- **THEN** the call returns an error that does not match `storage.ErrUnknownOutcome`

#### Scenario: BACKENDS-R052.S6 Untraced DNS or refused connections

- **GIVEN** an untraced transport whose failed attempts report only DNS or connection-refused errors
- **WHEN** a conditional write fails
- **THEN** the error does not match `storage.ErrUnknownOutcome`

#### Scenario: BACKENDS-R052.S7 Canceled context

- **GIVEN** a context already canceled or past its deadline
- **WHEN** a caller attempts a conditional write with a usable version where required
- **THEN** no request is sent, the error preserves `context.Canceled` or `context.DeadlineExceeded`, and it does not match `storage.ErrUnknownOutcome`

### Requirement: BACKENDS-R053 Inspect Azure account properties

The Azure Blob backend SHALL report hierarchical namespace and soft delete from account and blob-service properties using only GET and HEAD requests, reporting `storage.Unknown` for properties it cannot read or that are omitted.

#### Scenario: BACKENDS-R053.S1 Readable properties

- **GIVEN** readable account and blob-service properties
- **WHEN** a caller calls `Inspect`
- **THEN** its report reflects the hierarchical-namespace and soft-delete booleans as `storage.Yes` or `storage.No`, using only GET and HEAD requests

#### Scenario: BACKENDS-R053.S2 HNS accounts are reported, not refused

- **GIVEN** an HNS-enabled account and an otherwise valid configuration
- **WHEN** a caller constructs the backend and calls `Inspect` with permission to read account information
- **THEN** the backend does not reject the account and reports `HierarchicalNamespace` as `storage.Yes`

#### Scenario: BACKENDS-R053.S3 Unreadable account or service properties

- **GIVEN** a caller that cannot read account information or blob-service properties
- **WHEN** it calls `Inspect`
- **THEN** the inaccessible hierarchical-namespace or soft-delete property is `storage.Unknown` and a report is still returned

#### Scenario: BACKENDS-R053.S4 Omitted property values

- **GIVEN** a readable account or service response that omits the hierarchical-namespace boolean, the delete-retention policy or its enabled boolean
- **WHEN** a caller calls `Inspect`
- **THEN** the corresponding property is `storage.Unknown`

#### Scenario: BACKENDS-R053.S5 Unexpected account error

- **GIVEN** account-information retrieval fails with an unexpected error rather than access denial
- **WHEN** a caller calls `Inspect`
- **THEN** the inspection returns an error

### Requirement: BACKENDS-R054 Infer Azure versioning from allocation-state documents

The Azure Blob backend SHALL report versioning as `storage.Yes` only when an allocation-state JSON document under the backend prefix has a version ID, and otherwise as `storage.Unknown`.

#### Scenario: BACKENDS-R054.S1 A versioned document means versioning

- **GIVEN** an allocation-state JSON document under the backend prefix with a nonempty Azure version ID
- **WHEN** a caller calls `Inspect`
- **THEN** versioning is `storage.Yes`, even when an earlier inspected document has no version ID

#### Scenario: BACKENDS-R054.S2 Unproven versioning is unknown

- **GIVEN** allocation-state documents without version IDs, no allocation-state documents, denied allocation-state listing, or denied reading of a document's properties
- **WHEN** a caller calls `Inspect`
- **THEN** versioning is `storage.Unknown`, not `storage.No`, and inspection does not fail

#### Scenario: BACKENDS-R054.S3 Non-JSON keys are not queried

- **GIVEN** an allocations prefix containing only keys not ending in `.json`
- **WHEN** a caller calls `Inspect`
- **THEN** those keys are not queried for properties and versioning is `storage.Unknown`

#### Scenario: BACKENDS-R054.S4 Vanished document

- **GIVEN** a listed allocation-state JSON blob that disappears before its properties are read
- **WHEN** Azure returns `BlobNotFound` for that read
- **THEN** `Inspect` reports versioning as `storage.Unknown` without failing

#### Scenario: BACKENDS-R054.S5 Other unexpected failures

- **GIVEN** service-property retrieval, allocation-state listing or property retrieval fails for a reason other than tolerated access-denied or missing-blob conditions
- **WHEN** `Inspect` completes
- **THEN** it returns an error rather than a partial report

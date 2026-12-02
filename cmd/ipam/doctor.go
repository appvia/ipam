// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/big"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/appvia/ipam"
	"github.com/appvia/ipam/storage"
)

const doctorHelp = `Check backend support policy, access and data protection.

Checks:
  backend-classification  verified: PASS; unverified with explicit consent: WARN;
                          unverified without consent: FAIL. This is support
                          policy, not proof of connectivity or permission.
  backend                 pools/ can be listed and a pool document read.
  data-protection         versioning or soft delete is enabled (unknown: WARN).
  hierarchical-namespace  Azure accounts with a hierarchical namespace FAIL.
  root-overlap            usable same-family root pools with intersecting CIDRs FAIL
                          with both affected pool IDs. Read-only.
  root-registry           usable roots are compared with the overlap registry.
                          Missing or invalid state FAIL; pending or deleting
                          transitions WARN because they may still be in progress.
  write-probe             per pool: re-writes the authoritative allocation-state
                          document (allocations/<pool>.json after migration;
                          reservations/<pool>.json before it) with its
                          own bytes under a deliberately wrong version. A
                          precondition failure means writes are allowed and
                          conditional writes are honoured; access denied means
                          no write access; success means the backend IGNORES
                          conditional writes (FAIL; concurrent changes may
                          have been overwritten). A pool whose document
                          cannot be read is a WARN and is not written to.
  fragmentation           per pool: utilisation, free space, largest free block,
                          free blocks by prefix length and, for the pool's most
                          requested prefix length, how much of the free space is
                          allocatable and the fragmentation index. Read-only.
                          These metrics ignore cooling ranges; strict cooldown
                          may refuse even when allocatable > 0. Active cooling
                          ranges are counted separately as "cooling N".
                          WARN when the index is >= 0.5 and at least 4 such
                          prefixes would fit if the free space were packed, or
                          when the statistics cannot be read (not found,
                          unsupported schema or read error). Never FAIL; a WARN
                          makes the overall result WARN and the exit code stays 0.

--expect-write and --expect-no-write turn the write probe of a pool into an
assertion. Without consent on an unverified backend, doctor runs only available
read-only checks and explicitly skips write probes, including expectations.
Allow probes with --allow-unverified-backend or IPAM_ALLOW_UNVERIFIED_BACKEND=true
after evaluating conditional-write safety. See
https://github.com/appvia/ipam#supported-backends

Doctor never creates or deletes data, but its write probe can change data on a
backend that ignores conditional writes, including overwriting concurrent changes.
It cannot prove conditional deletion, because probing that would delete data.

Exit codes: 0 no failed check, 6 at least one failed check (1, 2 as usual).`

const (
	statusPass = "PASS"
	statusWarn = "WARN"
	statusFail = "FAIL"

	// probeVersion is the version the write probe sends as If-Match. It must be
	// a well-formed Azure ETag (a quoted "0x" plus hex): Azure Blob Storage
	// answers any other If-Match (unquoted, or quoted non-hex such as
	// "doctor-probe") with 412 before it checks permissions, which would report
	// a reader as "write allowed". It can never match a real version: Azure
	// ETags encode a non-zero timestamp, S3 ETags are MD5-based hex without
	// "0x", and the file and memory backends use unquoted versions.
	probeVersion storage.Version = `"0x000000000000000"`
)

type checkResult struct {
	Check  string             `json:"check"`
	Pool   string             `json:"pool,omitempty"`
	Status string             `json:"status"`
	Detail string             `json:"detail"`
	Stats  *fragmentationJSON `json:"stats,omitempty"`
}

// fragmentationJSON is the machine-readable form of a fragmentation check.
// Numbers are decimal strings; allocatable, capacity and fragmentation_index
// are empty when the pool has no reference prefix length.
type fragmentationJSON struct {
	Utilization        string          `json:"utilization"`
	Total              string          `json:"total"`
	Free               string          `json:"free"`
	Allocatable        string          `json:"allocatable"`
	Capacity           string          `json:"capacity"`
	FragmentationIndex string          `json:"fragmentation_index"`
	LargestFree        string          `json:"largest_free"`
	FreeBlocks         []freeBlockJSON `json:"free_blocks"`
	ReferenceLength    int             `json:"reference_length"`
	Strategy           string          `json:"strategy"`
	Cooldown           string          `json:"cooldown"`
}

type freeBlockJSON struct {
	PrefixLength int `json:"prefix_length"`
	Count        int `json:"count"`
}

const (
	// fragmentationMinCapacity is the smallest capacity for which a high
	// fragmentation index (>= 1/2) is a WARN.
	fragmentationMinCapacity = 4
)

type doctorReport struct {
	Result string        `json:"result"`
	Checks []checkResult `json:"checks"`
}

type doctorFailedError struct{ failed int }

func (e *doctorFailedError) Error() string {
	return fmt.Sprintf("doctor: %d check(s) failed", e.failed)
}

func (c *cli) doctorCommand() *cobra.Command {
	var expectWrite, expectNoWrite []string

	cmd := &cobra.Command{
		Use:   "doctor [--expect-write POOL...] [--expect-no-write POOL...]",
		Short: "Check backend support policy, access, data protection and write permission",
		Long:  doctorHelp,
		Args:  cobra.NoArgs,
		RunE: c.leaf(func(cmd *cobra.Command, _ []string) error {
			expectations, err := writeExpectations(expectWrite, expectNoWrite)
			if err != nil {
				return err
			}

			backend, err := c.prepareDoctorBackend(cmd)
			if err != nil {
				return err
			}

			probeEnabled := backend.classification == ipam.BackendVerified || backend.allowUnverified
			report := doctorReport{Checks: []checkResult{checkBackendClassification(backend)}}

			store, err := c.openDoctorStorage(cmd.Context(), backend)
			if err != nil {
				if backend.classification == ipam.BackendVerified {
					return err
				}

				report.add(checkResult{Check: "backend", Status: statusFail, Detail: "cannot construct unverified backend for diagnosis"})

				if !probeEnabled {
					report.add(skippedWriteProbes(doctorPools(nil, expectations))...)
				}
			} else {
				if closer, ok := store.(io.Closer); ok {
					c.closers = append(c.closers, closer)
				}

				diagnostics := diagnose(cmd.Context(), store, strings.HasPrefix(backend.url, "file:"), expectations, probeEnabled)
				report.add(diagnostics.Checks...)
			}

			report = report.finish()

			if err := c.printDoctor(report); err != nil {
				return err
			}

			if failed := report.count(statusFail); failed > 0 {
				return &doctorFailedError{failed: failed}
			}

			return nil
		}),
	}

	cmd.Flags().StringArrayVar(&expectWrite, "expect-write", nil, "pool that must be writable (repeatable)")
	cmd.Flags().StringArrayVar(&expectNoWrite, "expect-no-write", nil, "pool that must not be writable (repeatable)")

	return cmd
}

// Diagnostic construction consent is scoped to opening, never to the checks or
// the operator's consent used for classification, warnings and probes.
func (c *cli) openDoctorStorage(ctx context.Context, backend backendSelection) (storage.Storage, error) {
	if backend.classification == ipam.BackendUnverified {
		return c.openStorage(ipam.WithAllowUnverifiedBackend(ctx), backend.url)
	}

	return c.openStorage(backend.openingContext(ctx), backend.url)
}

func checkBackendClassification(backend backendSelection) checkResult {
	result := checkResult{Check: "backend-classification", Status: statusPass,
		Detail: "verified support policy; not evidence of connectivity, permission or conditional-write enforcement"}
	if backend.classification == ipam.BackendVerified {
		return result
	}

	if backend.allowUnverified {
		result.Status = statusWarn
		result.Detail = "unverified; explicit consent permits use but does not prove conditional-write enforcement. " +
			"Consent: --allow-unverified-backend or IPAM_ALLOW_UNVERIFIED_BACKEND=true. See https://github.com/appvia/ipam#supported-backends"
	} else {
		result.Status = statusFail
		result.Detail = "unverified; no explicit consent; ordinary use refused. Use --allow-unverified-backend or " +
			"IPAM_ALLOW_UNVERIFIED_BACKEND=true after evaluating conditional-write safety. See https://github.com/appvia/ipam#supported-backends"
	}

	return result
}

// writeExpectations maps each pool to true (write expected) or false (no
// write expected).
func writeExpectations(write, noWrite []string) (map[string]bool, error) {
	expectations := map[string]bool{}

	for _, pools := range []struct {
		ids      []string
		writable bool
	}{{write, true}, {noWrite, false}} {
		for _, id := range pools.ids {
			if id == "" || id == "." || id == ".." || strings.ContainsAny(id, "/\\") {
				return nil, usagef("invalid pool %q", id)
			}

			if previous, seen := expectations[id]; seen && previous != pools.writable {
				return nil, usagef("pool %q is in both --expect-write and --expect-no-write", id)
			}

			expectations[id] = pools.writable
		}
	}

	return expectations, nil
}

// diagnose runs every check. It only reads, apart from the write probe, which
// sends a pool's own allocation-state bytes under a version that cannot match.
func diagnose(ctx context.Context, store storage.Storage, fileBackend bool, expectations map[string]bool, probeEnabled bool) doctorReport {
	var report doctorReport

	pools, backend := checkBackend(ctx, store)
	report.add(backend)

	pools = doctorPools(pools, expectations)

	if backend.Status == statusFail {
		if !probeEnabled {
			report.add(skippedWriteProbes(pools)...)
		}

		return report.finish()
	}

	report.add(checkProtection(ctx, store, fileBackend)...)

	if probeEnabled {
		for _, id := range pools {
			expectation, expected := expectations[id]
			report.add(probeWrite(ctx, store, id, expectation, expected))
		}
	} else {
		report.add(skippedWriteProbes(pools)...)
	}

	client := ipam.New(store)
	report.add(checkRootPools(ctx, client)...)

	for _, id := range pools {
		report.add(checkFragmentation(ctx, client, id))
	}

	return report.finish()
}

func doctorPools(discovered []string, expectations map[string]bool) []string {
	for id := range expectations {
		if !slices.Contains(discovered, id) {
			discovered = append(discovered, id)
		}
	}

	slices.Sort(discovered)

	return slices.Compact(discovered)
}

func skippedWriteProbes(pools []string) []checkResult {
	if len(pools) == 0 {
		pools = []string{""}
	}

	results := make([]checkResult, 0, len(pools))
	for _, pool := range pools {
		results = append(results, checkResult{Check: "write-probe", Pool: pool, Status: statusWarn,
			Detail: "write probes skipped: backend is unverified and no opt-in was supplied"})
	}

	return results
}

func checkBackend(ctx context.Context, store storage.Storage) ([]string, checkResult) {
	result := checkResult{Check: "backend", Status: statusFail}

	keys, err := store.List(ctx, "pools/")
	if err != nil {
		result.Detail = fmt.Sprintf("cannot list pools/: %v", err)
		return nil, result
	}

	var pools []string

	for _, key := range keys {
		id, ok := strings.CutSuffix(strings.TrimPrefix(key, "pools/"), ".json")
		if ok && validDoctorPoolID(id) {
			pools = append(pools, id)
		}
	}

	if len(pools) > 0 {
		if _, _, err := store.Get(ctx, "pools/"+pools[0]+".json"); err != nil {
			result.Detail = fmt.Sprintf("cannot read pools/%s.json: %v", pools[0], err)
			return pools, result
		}
	}

	result.Status = statusPass
	result.Detail = fmt.Sprintf("pools/ is listable and readable (%d pool(s))", len(pools))

	return pools, result
}

func checkRootPools(ctx context.Context, client *ipam.Client) []checkResult {
	diagnostics, err := client.DiagnoseRootPools(ctx)
	if err != nil {
		class := "read error"

		switch {
		case errors.Is(err, ipam.ErrUnsupportedSchema):
			class = "unsupported schema"
		case errors.Is(err, ipam.ErrInvalidArgument), errors.Is(err, ipam.ErrInvalidCIDR):
			class = "invalid stored state"
		}

		return []checkResult{{
			Check:  "root-registry",
			Status: statusFail,
			Detail: "root pool diagnosis unavailable: " + class,
		}}
	}

	if len(diagnostics) == 0 {
		return []checkResult{{
			Check:  "root-registry",
			Status: statusPass,
			Detail: "usable root pools and root registry are consistent",
		}}
	}

	results := make([]checkResult, 0, len(diagnostics))

	for _, diagnostic := range diagnostics {
		status := statusFail
		if strings.Contains(diagnostic.Detail, "may be in progress or interrupted") {
			status = statusWarn
		}

		results = append(results, checkResult{
			Check:  diagnostic.Check,
			Pool:   strings.Join(diagnostic.PoolIDs, ","),
			Status: status,
			Detail: diagnostic.Detail,
		})
	}

	return results
}

func validDoctorPoolID(id string) bool {
	if len(id) == 0 || len(id) > 63 || id[0] == '-' || id[len(id)-1] == '-' {
		return false
	}

	for _, character := range id {
		if character != '-' && (character < '0' || character > '9') &&
			(character < 'a' || character > 'z') {
			return false
		}
	}

	return true
}

func checkProtection(ctx context.Context, store storage.Storage, fileBackend bool) []checkResult {
	protection := checkResult{Check: "data-protection"}
	namespace := checkResult{Check: "hierarchical-namespace"}

	info := storage.Info{}

	inspector, ok := store.(storage.Inspector)
	if ok {
		var err error

		info, err = inspector.Inspect(ctx)
		if err != nil {
			protection.Status = statusFail
			protection.Detail = fmt.Sprintf("cannot inspect the backend: %v", err)
			namespace.Status = statusWarn
			namespace.Detail = "not determined: inspecting the backend failed"

			return []checkResult{protection, namespace}
		}
	}

	versions := fmt.Sprintf("versioning %s, soft delete %s", info.Versioning, info.SoftDelete)

	switch {
	case info.Versioning == storage.Yes || info.SoftDelete == storage.Yes:
		protection.Status = statusPass
		protection.Detail = versions
	case info.Versioning == storage.No && info.SoftDelete == storage.No:
		protection.Status = statusFail
		protection.Detail = versions + ": an overwritten or deleted document cannot be recovered"
	case fileBackend:
		protection.Status = statusWarn
		protection.Detail = "versioning and soft delete are not applicable to file:// backends; back up the directory"
	default:
		protection.Status = statusWarn
		protection.Detail = versions + ": could not confirm that documents can be recovered"
	}

	switch info.HierarchicalNamespace {
	case storage.Yes:
		namespace.Status = statusFail
		namespace.Detail = "hierarchical namespace (Data Lake Gen2) is enabled; it is not supported"
	case storage.No:
		namespace.Status = statusPass
		namespace.Detail = "no hierarchical namespace"
	default:
		namespace.Status = statusWarn
		namespace.Detail = "hierarchical namespace could not be determined"
	}

	return []checkResult{protection, namespace}
}

// probeWrite re-writes the authoritative allocation-state document with its
// own bytes under a version that cannot match, so a backend honouring
// conditional writes rejects it and a backend ignoring them writes identical
// content.
func probeWrite(ctx context.Context, store storage.Storage, pool string, wantWrite, expected bool) checkResult {
	result := checkResult{Check: "write-probe", Pool: pool, Status: statusFail}
	allocationsKey := "allocations/" + pool + ".json"
	legacyKey := "reservations/" + pool + ".json"

	newData, _, newErr := store.Get(ctx, allocationsKey)
	legacyData, _, legacyErr := store.Get(ctx, legacyKey)

	for _, state := range []struct {
		key string
		err error
	}{{allocationsKey, newErr}, {legacyKey, legacyErr}} {
		if state.err != nil && !errors.Is(state.err, storage.ErrNotFound) {
			result.Status = statusWarn
			result.Detail = fmt.Sprintf("allocation-state document not readable at %s (%v); write probe skipped", state.key, state.err)

			return result
		}
	}

	if newErr == nil && legacyErr == nil {
		result.Status = statusWarn
		result.Detail = "both allocations and legacy reservations documents exist; write probe skipped"

		return result
	}

	key := allocationsKey
	data := newData

	if newErr != nil {
		key = legacyKey
		data = legacyData
	}

	if newErr != nil && legacyErr != nil {
		result.Status = statusWarn
		result.Detail = "no allocation-state document; write probe skipped"

		return result
	}

	var writable bool

	_, err := store.PutIfMatch(ctx, key, data, probeVersion)

	switch {
	case err == nil:
		result.Detail = "CRITICAL: conditional writes ignored: a write with a wrong version succeeded " +
			"(the same bytes were written, so the content is unchanged); concurrent changes can be lost"

		return result
	case errors.Is(err, storage.ErrPreconditionFailed):
		writable = true
	case errors.Is(err, storage.ErrAccessDenied):
		writable = false
	default:
		result.Detail = fmt.Sprintf("write probe failed: %v", err)
		return result
	}

	switch {
	case expected && wantWrite && !writable:
		result.Detail = "write denied, but --expect-write was given"
	case expected && !wantWrite && writable:
		result.Detail = "write allowed, but --expect-no-write was given"
	case writable:
		result.Status = statusPass
		result.Detail = "write allowed; conditional writes honoured"
	default:
		result.Status = statusPass
		result.Detail = "write denied"
	}

	return result
}

// checkFragmentation reports a pool's free-space statistics. It only reads and
// never FAILs: unavailable statistics are a WARN naming the error class, not
// the underlying error text, which could carry a URL.
func checkFragmentation(ctx context.Context, client *ipam.Client, pool string) checkResult {
	result := checkResult{Check: "fragmentation", Pool: pool, Status: statusWarn}

	stats, err := client.PoolStats(ctx, pool, 0)
	if err != nil {
		class := "read error"

		switch {
		case errors.Is(err, ipam.ErrNotFound):
			class = "not found"
		case errors.Is(err, ipam.ErrUnsupportedSchema):
			class = "unsupported schema"
		}

		result.Detail = "statistics unavailable: " + class

		return result
	}

	result.Detail = fragmentationDetail(stats)
	result.Stats = fragmentationStats(stats)

	result.Status = statusPass
	if stats.FragmentationIndex != nil && stats.Capacity != nil &&
		stats.Capacity.Cmp(big.NewInt(fragmentationMinCapacity)) >= 0 &&
		stats.FragmentationIndex.Cmp(big.NewRat(1, 2)) >= 0 {
		result.Status = statusWarn
	}

	return result
}

func utilization(stats ipam.PoolStats) *big.Rat {
	if stats.Total.Sign() == 0 {
		return new(big.Rat)
	}

	used := new(big.Int).Sub(stats.Total, stats.Free)

	return new(big.Rat).SetFrac(used, stats.Total)
}

func fragmentationDetail(stats ipam.PoolStats) string {
	percent := new(big.Rat).Mul(utilization(stats), big.NewRat(100, 1))
	largest := "none"

	if stats.Largest.IsValid() {
		largest = fmt.Sprintf("/%d", stats.Largest.Bits())
	}

	blocks := make([]string, 0, len(stats.Histogram))
	for _, block := range stats.Histogram {
		blocks = append(blocks, fmt.Sprintf("/%d:%d", block.PrefixLength, block.Count))
	}

	if len(blocks) == 0 {
		blocks = append(blocks, "none")
	}

	detail := fmt.Sprintf("util %s%%, free %s of %s, largest %s, blocks %s",
		percent.FloatString(1), stats.Free, stats.Total, largest, strings.Join(blocks, " "))

	if stats.ReferenceLength != 0 && stats.Allocatable != nil && stats.Capacity != nil {
		detail += fmt.Sprintf(", /%d allocatable %s of %s", stats.ReferenceLength, stats.Allocatable, stats.Capacity)

		if stats.FragmentationIndex != nil {
			detail += ", index " + stats.FragmentationIndex.FloatString(2)
		}
	}

	if stats.Cooling > 0 {
		detail += fmt.Sprintf(", cooling %d", stats.Cooling)
	}

	return detail
}

func fragmentationStats(stats ipam.PoolStats) *fragmentationJSON {
	out := &fragmentationJSON{
		Utilization:     utilization(stats).FloatString(4),
		Total:           stats.Total.String(),
		Free:            stats.Free.String(),
		FreeBlocks:      make([]freeBlockJSON, 0, len(stats.Histogram)),
		ReferenceLength: stats.ReferenceLength,
		Strategy:        string(stats.Policy.Strategy),
		Cooldown:        "none",
	}

	if stats.Largest.IsValid() {
		out.LargestFree = stats.Largest.String()
	}

	for _, block := range stats.Histogram {
		out.FreeBlocks = append(out.FreeBlocks, freeBlockJSON{PrefixLength: block.PrefixLength, Count: block.Count})
	}

	if stats.Allocatable != nil {
		out.Allocatable = stats.Allocatable.String()
	}

	if stats.Capacity != nil {
		out.Capacity = stats.Capacity.String()
	}

	if stats.FragmentationIndex != nil {
		out.FragmentationIndex = stats.FragmentationIndex.FloatString(2)
	}

	if mode := stats.Policy.Cooldown.Mode; mode != ipam.CooldownNone {
		out.Cooldown = fmt.Sprintf("%s %s", mode, stats.Policy.Cooldown.Duration)
	}

	return out
}

func (r *doctorReport) add(checks ...checkResult) {
	r.Checks = append(r.Checks, checks...)
}

func (r *doctorReport) count(status string) int {
	n := 0

	for _, check := range r.Checks {
		if check.Status == status {
			n++
		}
	}

	return n
}

func (r *doctorReport) finish() doctorReport {
	switch {
	case r.count(statusFail) > 0:
		r.Result = "fail"
	case r.count(statusWarn) > 0:
		r.Result = "warn"
	default:
		r.Result = "pass"
	}

	return *r
}

func (c *cli) printDoctor(report doctorReport) error {
	if c.output == "json" {
		return writeJSON(c.stdout, report)
	}

	table := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(table, "CHECK\tPOOL\tSTATUS\tDETAIL")

	for _, check := range report.Checks {
		_, _ = fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", check.Check, dash(check.Pool), check.Status, check.Detail)
	}

	if err := table.Flush(); err != nil {
		return err
	}

	_, err := fmt.Fprintf(c.stdout, "RESULT: %s\n", report.Result)

	return err
}

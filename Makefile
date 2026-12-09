# Copyright 2026 Appvia Ltd.
# SPDX-License-Identifier: Apache-2.0

BINARY := ipam
VERSION ?= dev

.PHONY: build test test-integration lint lint-docs license-headers check-license-headers test-scripts

build:
	go build -ldflags "-X main.version=$(VERSION)" -o $(BINARY) ./cmd/ipam

test:
	go test ./... -count=1 -race -timeout 20m

# Emulator-backed tests only: the unit suite runs in `make test`, so a unit-test
# flake can't fail this target. Each integration test skips itself without its
# IPAM_TEST_* / AZURE_STORAGE_CONNECTION_STRING variables.
test-integration:
	go test -tags integration ./storage/azblob ./storage/s3 -count=1 $(TEST_FLAGS)
	go test -tags integration ./cmd/ipam -run '^TestDoctor(Azurite|S3Emulator)$$' -count=1 $(TEST_FLAGS)

lint:
	golangci-lint run
	./scripts/license-headers.sh --check

lint-docs:
	markdownlint-cli2 "**/*.md"

license-headers:
	./scripts/license-headers.sh

check-license-headers:
	./scripts/license-headers.sh --check

test-scripts:
	./scripts/test-license-headers.sh

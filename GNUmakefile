# Everyday commands. `make` alone formats, lints, installs and regenerates docs.

default: fmt lint install generate

build:
	go build -v ./...

# Installs the provider binary into $(go env GOPATH)/bin, where a dev_overrides
# block can point Terraform at it (see README.md, "Trying a local build").
install: build
	go install -v ./...

# The same checks CI runs on every push and pull request (see CONTRIBUTING.md).
check: vet lint fmt-check test

# Type check: compiles every package, tests included, and runs go vet's
# checks on top. Go's counterpart of ty / mypy.
vet:
	go vet ./...

# Go's counterpart of ruff check. The linters are listed in .golangci.yml.
lint:
	golangci-lint run

# Fails when a file isn't formatted (gofmt, goimports). Like ruff format --check.
fmt-check:
	golangci-lint fmt --diff

# Formats the examples and regenerates docs/ from the schemas, examples/ and templates/.
generate:
	cd tools; go generate ./...

# Formats the code in place. Like ruff format.
fmt:
	golangci-lint fmt

# Unit tests: the client against a fake API, and the provider through real
# Terraform commands against the same fake. Needs terraform on PATH.
test:
	go test -v -cover -timeout=120s -parallel=10 ./...

# Acceptance tests: create and delete real "tfacc-" databases. Needs
# TURSO_API_TOKEN and TURSO_ORGANIZATION (and optionally TURSO_ACC_GROUP).
testacc:
	TF_ACC=1 go test -v -cover -timeout 30m ./internal/provider/ -run 'TestAcc'

# Deletes "tfacc-" databases left over from interrupted acceptance runs.
sweep:
	go test ./internal/provider/ -v -sweep=all -timeout 10m

# A fake Turso API on localhost, for trying the provider without an account.
fake-api:
	go run ./internal/faketurso

.PHONY: check vet fmt fmt-check lint test testacc sweep build install generate fake-api

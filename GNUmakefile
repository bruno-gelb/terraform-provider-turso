# Everyday commands. `make` alone formats, lints, installs and regenerates docs.

default: fmt lint install generate

build:
	go build -v ./...

# Installs the provider binary into $(go env GOPATH)/bin, where a dev_overrides
# block can point Terraform at it (see README.md, "Trying a local build").
install: build
	go install -v ./...

lint:
	golangci-lint run

# Formats the examples and regenerates docs/ from the schemas, examples/ and templates/.
generate:
	cd tools; go generate ./...

fmt:
	gofmt -s -w -e .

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

.PHONY: fmt lint test testacc sweep build install generate fake-api

# Terraform provider for Turso

[![version](https://img.shields.io/github/v/release/bruno-gelb/terraform-provider-turso?label=version)](https://github.com/bruno-gelb/terraform-provider-turso/releases/latest)
[![terraform registry](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fregistry.terraform.io%2Fv1%2Fproviders%2Fbruno-gelb%2Fturso&query=%24.versions%5B-1%3A%5D&prefix=v&label=terraform%20registry&logo=terraform&color=7B42BC&cacheSeconds=3600)](https://registry.terraform.io/providers/bruno-gelb/turso/latest)
[![opentofu registry](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fapi.opentofu.org%2Fregistry%2Fdocs%2Fproviders%2Fbruno-gelb%2Fturso%2Findex.json&query=%24.versions%5B0%5D.id&label=opentofu%20registry&logo=opentofu&color=FFDA18&cacheSeconds=3600)](https://search.opentofu.org/provider/bruno-gelb/turso/latest)
[![license](https://img.shields.io/github/license/bruno-gelb/terraform-provider-turso?color=orange)](LICENSE)
[![build](https://img.shields.io/github/actions/workflow/status/bruno-gelb/terraform-provider-turso/test.yml?branch=main&label=build)](https://github.com/bruno-gelb/terraform-provider-turso/actions/workflows/test.yml?query=branch%3Amain)
[![unit tests](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Fbruno-gelb%2Fterraform-provider-turso%2Fbadges%2Ftests.json)](https://github.com/bruno-gelb/terraform-provider-turso/actions/workflows/test.yml?query=branch%3Amain)
[![coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Fbruno-gelb%2Fterraform-provider-turso%2Fbadges%2Fcoverage.json)](https://github.com/bruno-gelb/terraform-provider-turso/actions/workflows/test.yml?query=branch%3Amain)

A Terraform and OpenTofu provider for [Turso Cloud](https://turso.tech), the hosted SQLite (libSQL) database. It
talks to Turso's [Platform API](https://docs.turso.tech/api-reference) and manages:

| | |
|---|---|
| `turso_database` | create, import and delete databases |
| `turso_database_configuration` | delete protection, blocked reads and writes, size limit |
| `ephemeral "turso_database_token"` | a database token that never lands in the state |
| `ephemeral "turso_group_token"` | the same for one token for every database in a group |
| `turso_database_token_rotation`, `turso_group_token_rotation` | invalidate every token of a database or group, by bumping `rotation` |
| `data "turso_database"`, `"turso_group"`, `"turso_locations"` | read what exists |

Documentation for each one: [docs/](docs/index.md), also on the
[Terraform Registry](https://registry.terraform.io/providers/bruno-gelb/turso/latest/docs) and the
[OpenTofu Registry](https://search.opentofu.org/provider/bruno-gelb/turso/latest).

## Why this provider

Turso has no official Terraform provider. The community one keeps database tokens in the Terraform state, where
anyone who can read the state can read them. Here the token is an
[ephemeral resource](https://developer.hashicorp.com/terraform/language/resources/ephemeral): Terraform keeps it in
memory for one run and passes it to a write-only attribute, such as `secret_string_wo` of
`aws_secretsmanager_secret_version`. It never touches the state or the plan file.

```terraform
resource "turso_database" "app" {
  name  = "app-prod"
  group = "default"
}

ephemeral "turso_database_token" "app" {
  database    = turso_database.app.name
  database_id = turso_database.app.id # wait for the database when it's new
}

resource "aws_secretsmanager_secret_version" "turso_token" {
  secret_id                = aws_secretsmanager_secret.turso_token.id
  secret_string_wo         = ephemeral.turso_database_token.app.token
  secret_string_wo_version = 1 # bump to store a fresh token
}
```

The full walk-through, with rotation and importing existing databases:
[docs/guides/aws-secrets-manager.md](docs/guides/aws-secrets-manager.md).

## Using it

The provider is in the [Terraform Registry](https://registry.terraform.io/providers/bruno-gelb/turso/latest) and the
[OpenTofu Registry](https://search.opentofu.org/provider/bruno-gelb/turso/latest), signed with the key
`14F128847458CF29`. Both find it as `bruno-gelb/turso`:

```terraform
terraform {
  required_version = ">= 1.11"

  required_providers {
    turso = {
      source  = "bruno-gelb/turso"
      version = "~> 0.2"
    }
  }
}

provider "turso" {
  organization = "my-org"
}
```

with a Turso platform API token in `TURSO_API_TOKEN`. Scope the token to the organization, or better to one group,
with the scopes `read`, `db:create`, `db:delete`, `db:configure` and `db:mint-token`, plus `group:mint-token` for
`turso_group_token` ([Create API token](https://docs.turso.tech/api-reference/tokens/create)).

If your configuration still has `source = "registry.opentofu.org/bruno-gelb/turso"` from before the Terraform
Registry listing, switch it to `bruno-gelb/turso` and run `terraform init -upgrade`.

Requirements: Terraform 1.10+ for the ephemeral token, 1.11+ to pass it to a write-only attribute; or OpenTofu 1.11+.

## Development

You need [Go](https://go.dev/doc/install) (the version in `go.mod` or later) and
[Terraform](https://developer.hashicorp.com/terraform/install) on your `PATH`.

```bash
make check     # everything CI checks: go vet, golangci-lint, formatting, unit tests
make test      # unit tests only: no Turso account needed
make fmt       # format the code
make generate  # regenerate docs/ after changing a schema, an example or a template
```

Branches, commit messages and the checks a pull request must pass: [CONTRIBUTING.md](CONTRIBUTING.md).

### Reading the code

The provider is two layers:

- [`internal/turso`](internal/turso) is a plain Go client for the Platform API: one method per API call, no
  Terraform in it. [`client.go`](internal/turso/client.go) sends requests and retries the ones that are safe to
  retry; [`databases.go`](internal/turso/databases.go), [`groups.go`](internal/turso/groups.go) and
  [`tokens.go`](internal/turso/tokens.go) are the calls.
  It's written by hand rather than generated from Turso's
  [OpenAPI spec](https://docs.turso.tech/api-reference/openapi.json): the provider needs 11 of its ~50 endpoints,
  and the hand-written version is shorter and easier to read.
- [`internal/provider`](internal/provider) is the Terraform side, built on HashiCorp's
  [Plugin Framework](https://developer.hashicorp.com/terraform/plugin/framework). Each resource is a type with
  `Schema` (its attributes), `Create`, `Read`, `Update`, `Delete` and `ImportState`; each turns Terraform's plan or
  state into client calls. Start with [`provider.go`](internal/provider/provider.go), then
  [`database_resource.go`](internal/provider/database_resource.go).

[`internal/turso/tursotest`](internal/turso/tursotest) is a fake Platform API in memory, which the tests run against.

### Tests

- **Unit tests** (`make test`): the client against the fake API, and the provider through real `terraform` commands
  (plan, apply, import, destroy) against the same fake. They need `terraform` on `PATH` but no account.
- **Acceptance tests** (`make testacc`): the same lifecycle against real Turso. They create and delete databases named
  `tfacc-<random>` and touch nothing else. They need `TURSO_API_TOKEN` and `TURSO_ORGANIZATION`, and use the group
  in `TURSO_ACC_GROUP` (default `default`). `make sweep` deletes `tfacc-` databases left over from an interrupted
  run. In CI they run only by hand: the "Acceptance tests" workflow.

### Trying a local build

`make install` puts the binary in `$(go env GOPATH)/bin`. Point Terraform at it with a CLI config file:

```hcl
# dev.tfrc
provider_installation {
  dev_overrides {
    "bruno-gelb/turso" = "/home/you/go/bin"
  }
  direct {}
}
```

then `export TF_CLI_CONFIG_FILE=$PWD/dev.tfrc` and run `terraform plan` in any configuration that uses the provider
(skip `terraform init` for it). To try it without an account, `make fake-api` starts the fake API on localhost and
prints the environment variables that point the provider at it.

## Releasing

Tag `vX.Y.Z` and push the tag; GitHub Actions builds, signs and publishes. One-time setup of the signing key and the
registries: [RELEASING.md](RELEASING.md).

## Credits and license

Started from HashiCorp's
[terraform-provider-scaffolding-framework](https://github.com/hashicorp/terraform-provider-scaffolding-framework)
template. Licensed under the [Mozilla Public License 2.0](LICENSE), like the template.

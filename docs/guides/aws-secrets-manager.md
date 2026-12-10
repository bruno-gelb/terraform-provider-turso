---
page_title: "Database tokens in AWS Secrets Manager"
subcategory: ""
description: |-
  Store a Turso database token in AWS Secrets Manager without it ever landing in the Terraform state.
---

# Database tokens in AWS Secrets Manager

An application that connects to a Turso database needs a database token. Terraform can mint that token and store it
in AWS Secrets Manager, and with an ephemeral resource and a write-only attribute the token never appears in the state
file, the plan file or Terraform's output.

## Requirements

- Terraform 1.11 or later (OpenTofu 1.11 or later).
- AWS provider 5.88 or later, which added `secret_string_wo`. Use 6.50 or later: it fixes an
  `inconsistent final plan` error when the secret version depends on something created in the same apply.

## Configuration

```terraform
resource "turso_database" "app" {
  name  = "app-prod"
  group = "default"
}

# A token minted on every run and never written to the state or the plan.
ephemeral "turso_database_token" "app" {
  database = turso_database.app.name
  # Makes Terraform wait for the database when it's created in the same
  # apply.
  database_id = turso_database.app.id
}

# The token goes straight into AWS Secrets Manager through a write-only
# attribute (Terraform 1.11+, AWS provider 5.88+; 6.50+ recommended).
resource "aws_secretsmanager_secret" "turso_token" {
  name = "app/turso-token"
}

resource "aws_secretsmanager_secret_version" "turso_token" {
  secret_id        = aws_secretsmanager_secret.turso_token.id
  secret_string_wo = ephemeral.turso_database_token.app.token

  # Terraform can't see a write-only value, so it writes one only when this
  # number changes. Bump it to store a fresh token.
  secret_string_wo_version = 1
}
```

How it fits together:

1. `ephemeral "turso_database_token"` mints a token. Terraform keeps it in memory for the length of the run.
2. `secret_string_wo` is write-only: the AWS provider sends it to Secrets Manager and doesn't save it.
3. Terraform can't compare a value it never saved, so it writes the secret only when `secret_string_wo_version`
   changes. The first apply writes version 1; later applies leave the secret alone.

## Things to know

- **Every plan and apply mints a token**, even when the secret isn't rewritten: Terraform opens ephemeral resources on
  every run. The extra tokens are never stored anywhere, so they can't leak from Terraform, but they stay valid until
  they expire. Set `expiration` when your application can live with rotating the token.
- **Rotating the token**: bump `secret_string_wo_version` and apply. The new token is stored, and the old one stays
  valid. Turso can't revoke a single token; `turso db tokens invalidate <database>` invalidates every token of the
  database at once, so store the new token first, restart the application, then invalidate.
- **Creating the database in the same apply**: set `database_id = turso_database.<name>.id`. Without it, Terraform
  tries to mint the token while planning, before the database exists, and fails with a 404.
- **Read-only access**: `authorization = "read-only"` mints a token that can't write.

## One token for a whole group

If your application connects to several databases of one group, it can use one group token instead of a token per
database. `ephemeral "turso_group_token"` takes the same attributes, with `group` in place of `database`:

```terraform
# One token for every database in the group, minted on every run and never
# written to the state or the plan.
ephemeral "turso_group_token" "app" {
  group      = "default"
  expiration = "30d"
}

# The token goes straight into AWS Secrets Manager through a write-only
# attribute (Terraform 1.11+, AWS provider 5.88+; 6.50+ recommended).
resource "aws_secretsmanager_secret" "turso_token" {
  name = "app/turso-group-token"
}

resource "aws_secretsmanager_secret_version" "turso_token" {
  secret_id        = aws_secretsmanager_secret.turso_token.id
  secret_string_wo = ephemeral.turso_group_token.app.token

  # Terraform can't see a write-only value, so it writes one only when this
  # number changes. Bump it to store a fresh token.
  secret_string_wo_version = 1
}
```

The token works for every database in the group. Everything above applies to it too, except that its tokens are
invalidated per group: `turso group tokens invalidate <group>`.

## Importing existing databases

Databases made in the dashboard can be imported by name, along with their settings:

```terraform
import {
  to = turso_database.app
  id = "app-prod"
}

import {
  to = turso_database_configuration.app
  id = "app-prod"
}
```

Run `terraform plan` after adding the import blocks and the matching resources: the plan should show the imports and
no other changes. If it shows a change to the configuration, the settings in your `.tf` file differ from what the
database has now.

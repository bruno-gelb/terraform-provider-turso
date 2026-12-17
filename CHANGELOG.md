## Unreleased

FEATURES:

* **New resources:** `turso_database_token_rotation` and `turso_group_token_rotation`: invalidate every
  token of a database or group as a planned change, by bumping `rotation`
  ([#8](https://github.com/bruno-gelb/terraform-provider-turso/issues/8)).

## 0.2.0 (December 10, 2026)

FEATURES:

* **New ephemeral resource:** `turso_group_token`: mints one token for every database in a group, never written to
  the state or the plan, like `turso_database_token`
  ([#6](https://github.com/bruno-gelb/terraform-provider-turso/issues/6)).

## 0.1.0 (December 10, 2026)

FEATURES:

* **New resource:** `turso_database`: create, read, import and delete databases.
* **New resource:** `turso_database_configuration`: delete protection, blocked reads and writes, size limit
  (older databases only: Turso refuses a size limit on new ones).
* **New ephemeral resource:** `turso_database_token`: mints a database token that is never written to the state or
  the plan, for write-only attributes such as `secret_string_wo` of `aws_secretsmanager_secret_version`.
* **New data sources:** `turso_database`, `turso_group`, `turso_locations` (the last needs an organization-level
  token).

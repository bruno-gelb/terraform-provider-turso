resource "turso_database" "app" {
  name  = "app-prod"
  group = "default"
}

resource "turso_database_configuration" "app" {
  database = turso_database.app.name

  # Turso refuses to delete the database while this is on. Removing this
  # resource leaves it on.
  delete_protection = true

  # No size_limit: Turso refuses one on new databases. It's only for older
  # databases that already have a limit.

  # Apply the settings again if the database is ever replaced.
  lifecycle {
    replace_triggered_by = [turso_database.app.id]
  }
}

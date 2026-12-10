resource "turso_database" "app" {
  name  = "app-prod"
  group = "default"

  # Replacing a database loses its data: changing name or group does that.
  lifecycle {
    prevent_destroy = true
  }
}

output "libsql_url" {
  value = "libsql://${turso_database.app.hostname}"
}

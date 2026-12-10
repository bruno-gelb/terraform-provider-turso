data "turso_database" "app" {
  name = "app-prod"
}

output "libsql_url" {
  value = "libsql://${data.turso_database.app.hostname}"
}

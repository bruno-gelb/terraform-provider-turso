data "turso_group" "default" {
  name = "default"
}

resource "turso_database" "app" {
  name  = "app-prod"
  group = data.turso_group.default.name
}

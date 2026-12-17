resource "turso_database" "app" {
  name  = "app-prod"
  group = "default"
}

# Creating this invalidates every token minted for the database so far.
# Bump rotation to do it again, and mint the replacement token after it
# in the same apply, or the rotation invalidates that one too.
resource "turso_database_token_rotation" "app" {
  database = turso_database.app.name
  rotation = 1
}

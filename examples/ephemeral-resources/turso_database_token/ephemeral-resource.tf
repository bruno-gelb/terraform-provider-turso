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

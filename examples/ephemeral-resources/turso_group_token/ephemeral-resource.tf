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

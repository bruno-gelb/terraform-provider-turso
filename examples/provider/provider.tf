terraform {
  # Ephemeral resources need 1.10; write-only attributes, like the
  # secret_string_wo that takes a token, need 1.11.
  required_version = ">= 1.11"

  required_providers {
    turso = {
      source  = "bruno-gelb/turso"
      version = "~> 0.1"
    }
  }
}

# The API token comes from the TURSO_API_TOKEN environment variable, which
# keeps it out of the configuration. The organization can come from
# TURSO_ORGANIZATION too.
provider "turso" {
  organization = "my-org"
}

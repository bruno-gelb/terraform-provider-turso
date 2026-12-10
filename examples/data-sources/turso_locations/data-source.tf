data "turso_locations" "all" {}

output "frankfurt" {
  # "AWS EU Central (Frankfurt)"
  value = data.turso_locations.all.locations["aws-eu-central-1"]
}

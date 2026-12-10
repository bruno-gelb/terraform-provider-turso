// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso/tursotest"
)

func TestUnitDataSources(t *testing.T) {
	server := tursotest.NewServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fakeProviderConfig(server) + `
resource "turso_database" "test" {
  name  = "app"
  group = data.turso_group.default.name
}

resource "turso_database_configuration" "test" {
  database     = turso_database.test.name
  block_writes = true
}

data "turso_group" "default" {
  name = "default"
}

data "turso_database" "test" {
  name = turso_database.test.name

  # Read after the settings are applied.
  depends_on = [turso_database_configuration.test]
}

data "turso_locations" "all" {}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.turso_group.default", tfjsonpath.New("primary_location"),
						knownvalue.StringExact("aws-eu-central-1")),
					statecheck.ExpectKnownValue("data.turso_database.test", tfjsonpath.New("hostname"),
						knownvalue.StringExact("app-test-org.aws-eu-central-1.turso.io")),
					statecheck.ExpectKnownValue("data.turso_database.test", tfjsonpath.New("block_writes"),
						knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("data.turso_database.test", tfjsonpath.New("delete_protection"),
						knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("data.turso_locations.all", tfjsonpath.New("locations").AtMapKey("aws-eu-central-1"),
						knownvalue.StringExact("AWS EU Central (Frankfurt)")),
				},
			},
		},
	})
}

func TestUnitDataSourceMissing(t *testing.T) {
	server := tursotest.NewServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      fakeProviderConfig(server) + `data "turso_group" "x" { name = "nope" }`,
				ExpectError: regexp.MustCompile(`group not found`),
			},
			{
				Config:      fakeProviderConfig(server) + `data "turso_database" "x" { name = "nope" }`,
				ExpectError: regexp.MustCompile(`could not find database`),
			},
		},
	})
}

// A group-scoped token can't list locations: the error says why and what to
// do instead, rather than a bare 403.
func TestUnitLocationsWithGroupToken(t *testing.T) {
	server := tursotest.NewServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "turso" {
  api_url      = %q
  api_token    = %q
  organization = %q
}

data "turso_locations" "all" {}
`, server.URL, tursotest.GroupToken, tursotest.Organization),
				ExpectError: regexp.MustCompile(`(?s)403\s+Forbidden.*scoped\s+to\s+a\s+group`),
			},
		},
	})
}

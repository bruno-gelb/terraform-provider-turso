// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso/tursotest"
)

func TestUnitDatabaseTokenEphemeralResource(t *testing.T) {
	server := tursotest.NewServer(t)

	resource.UnitTest(t, resource.TestCase{
		// Ephemeral resources arrived in Terraform 1.10.
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			// The database and the token in one apply. Without database_id,
			// Terraform mints the token while planning, before the database
			// exists, and the error says what to do.
			{
				Config: fakeProviderConfig(server) + `
resource "turso_database" "test" {
  name  = "app"
  group = "default"
}

ephemeral "turso_database_token" "test" {
  database = turso_database.test.name
}

provider "echo" {
  data = ephemeral.turso_database_token.test.token
}

resource "echo" "test" {}
`,
				ExpectError: regexp.MustCompile(`set database_id =\s+turso_database\.<name>\.id`),
			},
			// With database_id, Terraform waits for the database.
			{
				Config: fakeProviderConfig(server) + `
resource "turso_database" "test" {
  name  = "app"
  group = "default"
}

ephemeral "turso_database_token" "test" {
  database      = turso_database.test.name
  database_id   = turso_database.test.id
  authorization = "read-only"
  expiration    = "1d"
}

# echo copies the token into the state, so the test can look at it. Real
# configurations pass it to a write-only attribute instead.
provider "echo" {
  data = ephemeral.turso_database_token.test.token
}

resource "echo" "test" {}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("echo.test", tfjsonpath.New("data"),
						knownvalue.StringRegexp(regexp.MustCompile(`^fake-jwt\.app\.read-only\.1d\.\d+$`))),
				},
			},
		},
	})
}

func TestUnitDatabaseTokenErrors(t *testing.T) {
	server := tursotest.NewServer(t)

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fakeProviderConfig(server) + `
ephemeral "turso_database_token" "test" {
  database      = "app"
  authorization = "admin"
}
`,
				ExpectError: regexp.MustCompile(`value must be one of`),
			},
			{
				Config: fakeProviderConfig(server) + `
ephemeral "turso_database_token" "test" {
  database = "no-such-database"
}

provider "echo" {
  data = ephemeral.turso_database_token.test.token
}

resource "echo" "test" {}
`,
				ExpectError: regexp.MustCompile(`could not find database`),
			},
		},
	})
}

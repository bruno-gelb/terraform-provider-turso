// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso/tursotest"
)

func databaseConfig(server *tursotest.Server, name, group string) string {
	return fakeProviderConfig(server) + fmt.Sprintf(`
resource "turso_database" "test" {
  name  = %q
  group = %q
}
`, name, group)
}

func TestUnitDatabaseResource(t *testing.T) {
	server := tursotest.NewServer(t)
	server.AddGroup("other", "aws-us-east-1")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if server.HasDatabase("app") || server.HasDatabase("app2") {
				return fmt.Errorf("a database outlived destroy")
			}
			return nil
		},
		Steps: []resource.TestStep{
			// Create, then check what Read put in the state.
			{
				Config: databaseConfig(server, "app", "default"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("turso_database.test", tfjsonpath.New("id"),
						knownvalue.StringRegexp(regexp.MustCompile(`^[0-9a-f-]{36}$`))),
					statecheck.ExpectKnownValue("turso_database.test", tfjsonpath.New("hostname"),
						knownvalue.StringExact("app-test-org.aws-eu-central-1.turso.io")),
					statecheck.ExpectKnownValue("turso_database.test", tfjsonpath.New("primary_region"),
						knownvalue.StringExact("aws-eu-central-1")),
				},
			},
			// Import by name gives back the same state.
			{
				ResourceName:      "turso_database.test",
				ImportState:       true,
				ImportStateId:     "app",
				ImportStateVerify: true,
			},
			// Moving to another group replaces the database.
			{
				Config: databaseConfig(server, "app", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("turso_database.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("turso_database.test", tfjsonpath.New("primary_region"),
						knownvalue.StringExact("aws-us-east-1")),
				},
			},
			// Renaming replaces it too.
			{
				Config: databaseConfig(server, "app2", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("turso_database.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
			},
			// Deleted behind Terraform's back: the next plan creates it again.
			{
				PreConfig: func() { server.DeleteDatabaseOutOfBand("app2") },
				Config:    databaseConfig(server, "app2", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("turso_database.test", plancheck.ResourceActionCreate),
					},
				},
			},
		},
	})
}

func TestUnitDatabaseResourceErrors(t *testing.T) {
	server := tursotest.NewServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			// The name is checked before any API call.
			{
				Config:      databaseConfig(server, "Not_Valid", "default"),
				ExpectError: regexp.MustCompile(`lowercase letters, digits and dashes`),
			},
			// The API's own errors come through.
			{
				Config:      databaseConfig(server, "app", "no-such-group"),
				ExpectError: regexp.MustCompile(`group not found`),
			},
		},
	})
}

func TestUnitProviderNeedsCredentials(t *testing.T) {
	// Point the environment at nothing, so only the provider block counts.
	t.Setenv(envAPIToken, "")
	t.Setenv(envOrganization, "")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
provider "turso" {}
resource "turso_database" "test" {
  name  = "app"
  group = "default"
}`,
				ExpectError: regexp.MustCompile(`Missing Turso API token`),
			},
		},
	})
}

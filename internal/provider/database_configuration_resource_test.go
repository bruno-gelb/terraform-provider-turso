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

// configurationConfig is a database with a turso_database_configuration
// whose body is settings (empty for all the defaults).
func configurationConfig(server *tursotest.Server, settings string) string {
	return fakeProviderConfig(server) + fmt.Sprintf(`
resource "turso_database" "test" {
  name  = "app"
  group = "default"
}

resource "turso_database_configuration" "test" {
  database = turso_database.test.name
  %s
}
`, settings)
}

func expectSettings(protection, reads, writes bool, sizeLimit int64) []statecheck.StateCheck {
	address := "turso_database_configuration.test"
	return []statecheck.StateCheck{
		statecheck.ExpectKnownValue(address, tfjsonpath.New("delete_protection"), knownvalue.Bool(protection)),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("block_reads"), knownvalue.Bool(reads)),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("block_writes"), knownvalue.Bool(writes)),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("size_limit"), knownvalue.Int64Exact(sizeLimit)),
	}
}

func TestUnitDatabaseConfigurationResource(t *testing.T) {
	server := tursotest.NewServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if server.HasDatabase("app") {
				return fmt.Errorf("the database outlived destroy")
			}
			return nil
		},
		Steps: []resource.TestStep{
			// Everything left out: all off, no size limit.
			{
				Config:            configurationConfig(server, ""),
				ConfigStateChecks: expectSettings(false, false, false, 0),
			},
			// Turn everything on.
			{
				Config: configurationConfig(server, `
  delete_protection = true
  block_reads       = true
  block_writes      = true
  size_limit        = 268435456`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("turso_database_configuration.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: expectSettings(true, true, true, 268435456),
			},
			// Import by database name gives back the same state.
			{
				ResourceName:                         "turso_database_configuration.test",
				ImportState:                          true,
				ImportStateId:                        "app",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "database",
			},
			// Leaving size_limit out keeps it; the booleans go back to false.
			{
				Config:            configurationConfig(server, `delete_protection = true`),
				ConfigStateChecks: expectSettings(true, false, false, 268435456),
			},
			// Drift: someone turns protection off in the dashboard. The next
			// plan puts it back.
			{
				PreConfig: func() { server.SetDeleteProtection("app", false) },
				Config:    configurationConfig(server, `delete_protection = true`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("turso_database_configuration.test", plancheck.ResourceActionUpdate),
					},
				},
			},
			// Delete protection is really on: destroying everything fails.
			// The configuration resource leaves the state; the database stays.
			{
				Config:      fakeProviderConfig(server),
				ExpectError: regexp.MustCompile(`(?s)is\s+delete-protected.*delete_protection\s+=\s+false`),
			},
			// Bring the configuration back with protection off, so the test can
			// clean up. It's a create now: the failed destroy dropped it.
			{
				Config:            configurationConfig(server, `delete_protection = false`),
				ConfigStateChecks: expectSettings(false, false, false, 268435456),
			},
		},
	})
}

func TestUnitDatabaseConfigurationRemovalKeepsSettings(t *testing.T) {
	server := tursotest.NewServer(t)
	databaseOnly := fakeProviderConfig(server) + `
resource "turso_database" "test" {
  name  = "app"
  group = "default"
}
`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: configurationConfig(server, `delete_protection = true`),
			},
			// Remove only the configuration resource. Turso keeps the
			// protection, so destroying the database afterwards fails.
			{
				Config: databaseOnly,
			},
			{
				Config:      fakeProviderConfig(server),
				ExpectError: regexp.MustCompile(`delete protection`),
			},
			// Unprotect by hand, so the test can clean up.
			{
				PreConfig: func() { server.SetDeleteProtection("app", false) },
				Config:    databaseOnly,
			},
		},
	})
}

// A database that never had a size limit keeps 0 in the state. Changing any
// other setting must not send that 0 back: Turso refuses it ("size limit
// must be positive"). Found by the acceptance tests on 2026-12-10.
func TestUnitDatabaseConfigurationNoSizeLimitUpdate(t *testing.T) {
	server := tursotest.NewServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:            configurationConfig(server, ""),
				ConfigStateChecks: expectSettings(false, false, false, 0),
			},
			{
				Config:            configurationConfig(server, `block_writes = true`),
				ConfigStateChecks: expectSettings(false, false, true, 0),
			},
		},
	})
}

// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

// Acceptance tests run against the real Turso API, in the organization of
// TURSO_ORGANIZATION with the token in TURSO_API_TOKEN. They run only with
// TF_ACC=1 (`make testacc`), and they create and delete real databases.
//
// Every database they touch is named "tfacc-<random>", made by
// accDatabaseName. Nothing here reads, changes or deletes a database without
// that prefix. If a run dies halfway, the sweeper deletes the leftovers:
//
//	go test ./internal/provider -v -sweep=all
//
// TURSO_ACC_GROUP names the group to create databases in (default
// "default"). The token may be scoped to that group: TestAccLocations, the
// one test that needs an organization-level token, then checks the error
// that explains it instead.

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso"
)

// accPrefix starts the name of every database the acceptance tests create.
const accPrefix = "tfacc-"

// TestMain lets `go test -sweep=...` run the sweepers instead of the tests.
func TestMain(m *testing.M) {
	resource.TestMain(m)
}

func init() {
	resource.AddTestSweepers("turso_database", &resource.Sweeper{
		Name: "turso_database",
		F: func(_ string) error {
			client, err := accClient()
			if err != nil {
				return err
			}
			ctx := context.Background()
			databases, err := client.ListDatabases(ctx)
			if err != nil {
				return err
			}
			for _, db := range databases {
				// The prefix check is what keeps every other database safe.
				if !strings.HasPrefix(db.Name, accPrefix) {
					continue
				}
				off := false
				_, _ = client.UpdateDatabaseConfiguration(ctx, db.Name, turso.DatabaseConfiguration{DeleteProtection: &off})
				if err := client.DeleteDatabase(ctx, db.Name); err != nil && !turso.IsNotFound(err) {
					return fmt.Errorf("sweeping %s: %w", db.Name, err)
				}
			}
			return nil
		},
	})
}

// accPreCheck stops a test early when the credentials are missing.
func accPreCheck(t *testing.T) {
	t.Helper()
	for _, name := range []string{envAPIToken, envOrganization} {
		if os.Getenv(name) == "" {
			t.Fatalf("%s must be set for acceptance tests", name)
		}
	}
}

func accClient() (*turso.Client, error) {
	return turso.New(turso.Config{
		Token:        os.Getenv(envAPIToken),
		Organization: os.Getenv(envOrganization),
		BaseURL:      os.Getenv(envAPIURL),
	})
}

func accGroup() string {
	if group := os.Getenv("TURSO_ACC_GROUP"); group != "" {
		return group
	}
	return "default"
}

// accDatabaseName returns a fresh "tfacc-..." name.
func accDatabaseName() string {
	return acctest.RandomWithPrefix(strings.TrimSuffix(accPrefix, "-"))
}

// accCheckDestroyed fails when a test database outlives `terraform destroy`.
func accCheckDestroyed(name string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		client, err := accClient()
		if err != nil {
			return err
		}
		_, err = client.GetDatabase(context.Background(), name)
		if turso.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return fmt.Errorf("database %s still exists after destroy", name)
	}
}

// accConfig is a database, its settings, and the data sources that read
// them.
func accConfig(name, settings string) string {
	return fmt.Sprintf(`
resource "turso_database" "test" {
  name  = %[1]q
  group = %[2]q
}

resource "turso_database_configuration" "test" {
  database = turso_database.test.name
  %[3]s
}

data "turso_database" "test" {
  name       = turso_database.test.name
  depends_on = [turso_database_configuration.test]
}

data "turso_group" "test" {
  name = %[2]q
}
`, name, accGroup(), settings)
}

func TestAccDatabase(t *testing.T) {
	name := accDatabaseName()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(name),
		Steps: []resource.TestStep{
			{
				Config: accConfig(name, ""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("turso_database.test", tfjsonpath.New("hostname"),
						knownvalue.StringRegexp(regexp.MustCompile(`^`+name+`-`))),
					statecheck.ExpectKnownValue("turso_database_configuration.test", tfjsonpath.New("delete_protection"),
						knownvalue.Bool(false)),
					// A new database has no size limit: Turso reports "", the
					// state shows 0.
					statecheck.ExpectKnownValue("turso_database_configuration.test", tfjsonpath.New("size_limit"),
						knownvalue.Int64Exact(0)),
					statecheck.ExpectKnownValue("data.turso_database.test", tfjsonpath.New("group"),
						knownvalue.StringExact(accGroup())),
				},
			},
			{
				ResourceName:      "turso_database.test",
				ImportState:       true,
				ImportStateId:     name,
				ImportStateVerify: true,
			},
			// size_limit isn't set here: Turso refuses it on new databases
			// ("not supported for db-api controlled databases").
			{
				Config: accConfig(name, `
  delete_protection = true
  block_reads       = true
  block_writes      = true`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("turso_database_configuration.test", tfjsonpath.New("delete_protection"),
						knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("turso_database_configuration.test", tfjsonpath.New("block_reads"),
						knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("turso_database_configuration.test", tfjsonpath.New("block_writes"),
						knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("data.turso_database.test", tfjsonpath.New("delete_protection"),
						knownvalue.Bool(true)),
				},
			},
			{
				ResourceName:                         "turso_database_configuration.test",
				ImportState:                          true,
				ImportStateId:                        name,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "database",
			},
			// Protection really works: with the database and its settings
			// left out of the configuration, Terraform tries to delete it and
			// Turso refuses (403, "is delete-protected"). The settings
			// resource leaves the state; the database stays.
			{
				Config: fmt.Sprintf(`
data "turso_group" "test" {
  name = %q
}
`, accGroup()),
				ExpectError: regexp.MustCompile(`(?s)is\s+delete-protected.*delete_protection\s+=\s+false`),
			},
			// Turn protection off at the end, so destroy can delete it.
			{
				Config: accConfig(name, `delete_protection = false`),
			},
		},
	})
}

func TestAccDatabaseToken(t *testing.T) {
	name := accDatabaseName()

	resource.Test(t, resource.TestCase{
		PreCheck: func() { accPreCheck(t) },
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             accCheckDestroyed(name),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "turso_database" "test" {
  name  = %q
  group = %q
}

ephemeral "turso_database_token" "test" {
  database      = turso_database.test.name
  database_id   = turso_database.test.id
  authorization = "read-only"
  expiration    = "1h"
}

provider "echo" {
  data = ephemeral.turso_database_token.test.token
}

resource "echo" "test" {}
`, name, accGroup()),
				ConfigStateChecks: []statecheck.StateCheck{
					// A JWT: three base64url parts joined by dots.
					statecheck.ExpectKnownValue("echo.test", tfjsonpath.New("data"),
						knownvalue.StringRegexp(regexp.MustCompile(`^[\w-]+\.[\w-]+\.[\w-]+$`))),
				},
			},
		},
	})
}

// TestAccGroupToken mints a token for the group the tests use. It creates
// nothing, so there is nothing to destroy.
func TestAccGroupToken(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() { accPreCheck(t) },
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
ephemeral "turso_group_token" "test" {
  group         = %q
  authorization = "read-only"
  expiration    = "1h"
}

provider "echo" {
  data = ephemeral.turso_group_token.test.token
}

resource "echo" "test" {}
`, accGroup()),
				ConfigStateChecks: []statecheck.StateCheck{
					// A JWT: three base64url parts joined by dots.
					statecheck.ExpectKnownValue("echo.test", tfjsonpath.New("data"),
						knownvalue.StringRegexp(regexp.MustCompile(`^[\w-]+\.[\w-]+\.[\w-]+$`))),
				},
			},
		},
	})
}

// TestAccLocations reads the locations, which needs an organization-level
// token. With a group-scoped one it checks the explanation instead.
func TestAccLocations(t *testing.T) {
	// resource.Test skips without TF_ACC=1, but this test calls the API
	// itself first, so it has to skip on its own.
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("acceptance test: set %s=1 to run it", resource.EnvTfAcc)
	}
	accPreCheck(t)
	client, err := accClient()
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.ListLocations(context.Background())
	if turso.IsForbidden(err) {
		resource.Test(t, resource.TestCase{
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Steps: []resource.TestStep{{
				Config:      `data "turso_locations" "all" {}`,
				ExpectError: regexp.MustCompile(`(?s)403\s+Forbidden.*scoped\s+to\s+a\s+group`),
			}},
		})
		return
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `data "turso_locations" "all" {}`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.turso_locations.all", tfjsonpath.New("locations").AtMapKey("aws-eu-central-1"),
					knownvalue.NotNull()),
			},
		}},
	})
}

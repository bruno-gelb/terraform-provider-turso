// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso/tursotest"
)

func TestUnitDatabaseTokenRotationResource(t *testing.T) {
	server := tursotest.NewServer(t)
	config := func(rotation int) string {
		return fakeProviderConfig(server) + fmt.Sprintf(`
resource "turso_database" "test" {
  name  = "app"
  group = "default"
}

resource "turso_database_token_rotation" "test" {
  database = turso_database.test.name
  rotation = %d
}
`, rotation)
	}
	invalidated := func(want int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if got := server.TokensInvalidated("app"); got != want {
				return fmt.Errorf("tokens invalidated %d times, want %d", got, want)
			}
			return nil
		}
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Creating the trigger rotates once.
			{
				Config: config(1),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("turso_database_token_rotation.test",
						tfjsonpath.New("rotation"), knownvalue.Int64Exact(1)),
				},
				Check: invalidated(1),
			},
			// Applying again without a bump rotates no more: the plan
			// after the first apply is empty (UnitTest checks that).
			{
				Config: config(1),
				Check:  invalidated(1),
			},
			// Bumping rotation is an in-place update that rotates again.
			{
				Config: config(2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("turso_database_token_rotation.test",
							plancheck.ResourceActionUpdate),
					},
				},
				Check: invalidated(2),
			},
		},
	})
	// Destroying the trigger (UnitTest's last step) invalidates nothing.
	if got := server.TokensInvalidated("app"); got != 2 {
		t.Errorf("after destroy: tokens invalidated %d times, want 2", got)
	}
}

func TestUnitGroupTokenRotationResource(t *testing.T) {
	server := tursotest.NewServer(t)
	config := func(rotation int) string {
		return fakeProviderConfig(server) + fmt.Sprintf(`
resource "turso_group_token_rotation" "test" {
  group    = "default"
  rotation = %d
}
`, rotation)
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(1),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("turso_group_token_rotation.test",
						tfjsonpath.New("id"), knownvalue.StringExact("default")),
				},
			},
			{
				Config: config(2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("turso_group_token_rotation.test",
							plancheck.ResourceActionUpdate),
					},
				},
			},
		},
	})
	if got := server.GroupTokensInvalidated("default"); got != 2 {
		t.Errorf("after destroy: group tokens invalidated %d times, want 2", got)
	}
}

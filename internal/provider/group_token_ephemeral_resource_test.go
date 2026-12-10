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

func TestUnitGroupTokenEphemeralResource(t *testing.T) {
	server := tursotest.NewServer(t)

	resource.UnitTest(t, resource.TestCase{
		// Ephemeral resources arrived in Terraform 1.10.
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			// The defaults: full access, no expiration.
			{
				Config: fakeProviderConfig(server) + `
ephemeral "turso_group_token" "test" {
  group = "default"
}

# echo copies the token into the state, so the test can look at it. Real
# configurations pass it to a write-only attribute instead.
provider "echo" {
  data = ephemeral.turso_group_token.test.token
}

resource "echo" "test" {}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("echo.test", tfjsonpath.New("data"),
						knownvalue.StringRegexp(regexp.MustCompile(`^fake-group-jwt\.default\.full-access\.never\.\d+$`))),
				},
			},
			// The options reach the API. A new echo resource: echo.test keeps
			// the value it stored when it was created.
			{
				Config: fakeProviderConfig(server) + `
ephemeral "turso_group_token" "test" {
  group         = "default"
  authorization = "read-only"
  expiration    = "30d"
}

provider "echo" {
  data = ephemeral.turso_group_token.test.token
}

resource "echo" "options" {}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("echo.options", tfjsonpath.New("data"),
						knownvalue.StringRegexp(regexp.MustCompile(`^fake-group-jwt\.default\.read-only\.30d\.\d+$`))),
				},
			},
		},
	})

	// No database token was minted on the way: the group endpoint was used.
	if got := server.TokensMinted("default"); got != 0 {
		t.Errorf("database tokens minted = %d, want 0", got)
	}
}

func TestUnitGroupTokenErrors(t *testing.T) {
	server := tursotest.NewServer(t)

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fakeProviderConfig(server) + `
ephemeral "turso_group_token" "test" {
  group         = "default"
  authorization = "admin"
}
`,
				ExpectError: regexp.MustCompile(`value must be one of`),
			},
			{
				Config: fakeProviderConfig(server) + `
ephemeral "turso_group_token" "test" {
  group = "no-such-group"
}

provider "echo" {
  data = ephemeral.turso_group_token.test.token
}

resource "echo" "test" {}
`,
				ExpectError: regexp.MustCompile(`(?s)Can't\s+mint\s+a\s+group\s+token.*group\s+not\s+found`),
			},
		},
	})
}

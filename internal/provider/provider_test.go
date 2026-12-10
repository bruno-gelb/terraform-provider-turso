// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

// Two kinds of tests live in this package, and both run real Terraform
// commands (init, plan, apply, import, destroy) against the provider:
//
//   - Unit tests (TestUnit...) talk to tursotest, a fake Turso API in
//     memory. They need no account and run with plain `go test`.
//   - Acceptance tests (TestAcc...) talk to the real Turso API. They run only
//     with TF_ACC=1 and create and delete real databases, all named with the
//     "tfacc-" prefix. See acceptance_test.go.
//
// Both need a terraform binary: on PATH, or at TF_ACC_TERRAFORM_PATH.

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/echoprovider"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso/tursotest"
)

// protoV6ProviderFactories starts the provider in-process for each
// Terraform command a test runs. "echo" is a helper provider from
// terraform-plugin-testing: it copies an ephemeral value into the state, the
// only way a test can look at what an ephemeral resource returned.
var protoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"turso": providerserver.NewProtocol6WithError(New("test")()),
	"echo":  echoprovider.NewProviderServer(),
}

// fakeProviderConfig points the provider at a fake API server.
func fakeProviderConfig(server *tursotest.Server) string {
	return fmt.Sprintf(`
provider "turso" {
  api_url      = %q
  api_token    = %q
  organization = %q
}
`, server.URL, tursotest.Token, tursotest.Organization)
}

func TestProviderSchemaIsValid(t *testing.T) {
	// Building the server validates every schema in the provider.
	if _, err := protoV6ProviderFactories["turso"](); err != nil {
		t.Fatal(err)
	}
}

// Copyright IBM Corp. 2021, 2026
// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

//go:build generate

// Package tools pins the tools `make generate` runs, in their own module so
// they stay out of the provider's dependencies.
package tools

import (
	_ "github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs"
)

// Format the examples, which go into the documentation.
//go:generate terraform fmt -recursive ../examples/

// Generate the documentation in docs/ from the schemas, examples/ and templates/.
//go:generate go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs generate --provider-dir .. --provider-name turso

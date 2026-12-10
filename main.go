// Copyright IBM Corp. 2021, 2026
// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

// Command terraform-provider-turso is the provider binary. Terraform starts
// it and talks to it over gRPC; it isn't meant to be run by hand.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/bruno-gelb/terraform-provider-turso/internal/provider"
)

// version is set by GoReleaser at release time (see .goreleaser.yml).
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run the provider with support for debuggers like delve")
	flag.Parse()

	opts := providerserver.ServeOpts{
		// The address Terraform knows the provider by. OpenTofu reads the
		// same binary as registry.opentofu.org/bruno-gelb/turso.
		Address: "registry.terraform.io/bruno-gelb/turso",
		Debug:   debug,
	}

	if err := providerserver.Serve(context.Background(), provider.New(version), opts); err != nil {
		log.Fatal(err.Error())
	}
}

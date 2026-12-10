// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso"
)

// NewDatabaseTokenEphemeralResource is listed in
// TursoProvider.EphemeralResources. It is `ephemeral "turso_database_token"`:
// a token for one database. The code is in token_ephemeral_resource.go,
// shared with turso_group_token.
func NewDatabaseTokenEphemeralResource() ephemeral.EphemeralResource {
	return &tokenEphemeralResource{kind: tokenKind{
		name: "database",
		description: tokenDescription("Mints a token for connecting to a database", "database",
			"turso db tokens invalidate",
			"When the database is created in the same apply, also set `database_id = turso_database.<name>.id`. "+
				"Terraform mints tokens while planning, and the name is known before the database exists; the ID "+
				"isn't, so with it Terraform waits until the database is created."),
		targetDescription: "The name of the database the token is for.",
		extraAttributes: map[string]schema.Attribute{
			"database_id": schema.StringAttribute{
				MarkdownDescription: "Set it to `turso_database.<name>.id` when the database is created in the " +
					"same apply. The provider doesn't use the value: it is unknown until the database exists, which " +
					"makes Terraform wait for the database before minting the token.",
				Optional: true,
			},
		},
		mint: func(ctx context.Context, client *turso.Client, database string, in turso.TokenInput) (string, error) {
			return client.CreateDatabaseToken(ctx, database, in)
		},
		notFoundHint: "\n\nIf this configuration creates the database, set database_id = turso_database.<name>.id " +
			"in the turso_database_token block, so Terraform mints the token after creating the database.",
	}}
}

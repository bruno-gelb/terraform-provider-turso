// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/ephemeral"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso"
)

// NewGroupTokenEphemeralResource is listed in
// TursoProvider.EphemeralResources. It is `ephemeral "turso_group_token"`:
// one token for every database in a group, which many apps use instead of a
// token per database. The code is in token_ephemeral_resource.go, shared
// with turso_database_token.
//
// It has no group_id yet, the counterpart of database_id: that waits for a
// turso_group resource, whose ID it would take (issue #5).
func NewGroupTokenEphemeralResource() ephemeral.EphemeralResource {
	return &tokenEphemeralResource{kind: tokenKind{
		name: "group",
		description: tokenDescription("Mints one token for connecting to every database in a group", "group",
			"turso group tokens invalidate", ""),
		targetDescription: "The name of the group the token is for.",
		mint: func(ctx context.Context, client *turso.Client, group string, in turso.TokenInput) (string, error) {
			return client.CreateGroupToken(ctx, group, in)
		},
	}}
}

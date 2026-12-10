// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso"
)

var (
	_ ephemeral.EphemeralResource              = &databaseTokenEphemeralResource{}
	_ ephemeral.EphemeralResourceWithConfigure = &databaseTokenEphemeralResource{}
)

// NewDatabaseTokenEphemeralResource is listed in
// TursoProvider.EphemeralResources.
func NewDatabaseTokenEphemeralResource() ephemeral.EphemeralResource {
	return &databaseTokenEphemeralResource{}
}

// databaseTokenEphemeralResource is `ephemeral "turso_database_token"`.
//
// An ephemeral resource is the reason this provider exists. Terraform opens
// it during plan and apply, uses its result, and forgets it: the result is
// never written to the state or the plan file. Its value can only flow into
// places that are ephemeral too, such as a write-only attribute
// (`secret_string_wo` of aws_secretsmanager_secret_version), a provider
// block, or another ephemeral resource.
type databaseTokenEphemeralResource struct {
	client *turso.Client
}

type databaseTokenModel struct {
	Database      types.String `tfsdk:"database"`
	DatabaseID    types.String `tfsdk:"database_id"`
	Authorization types.String `tfsdk:"authorization"`
	Expiration    types.String `tfsdk:"expiration"`
	Token         types.String `tfsdk:"token"`
}

func (r *databaseTokenEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_token"
}

func (r *databaseTokenEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Mints a token for connecting to a database, without storing it in the Terraform " +
			"state or plan. Needs Terraform 1.10 or later, or OpenTofu 1.11 or later.\n\n" +
			"Pass `token` to a write-only attribute, such as `secret_string_wo` of " +
			"`aws_secretsmanager_secret_version`, so it goes straight into a secret store.\n\n" +
			"Terraform opens ephemeral resources on every plan and apply, so **every run mints a new token**, " +
			"even when nothing uses it. Turso can't revoke a single token: each one stays valid until its " +
			"`expiration`, or until all tokens of the database are invalidated (`turso db tokens invalidate`). " +
			"A token that is never stored anywhere can't leak, but set `expiration` where you can.\n\n" +
			"When the database is created in the same apply, also set `database_id = turso_database.<name>.id`. " +
			"Terraform mints tokens while planning, and the name is known before the database exists; the ID " +
			"isn't, so with it Terraform waits until the database is created.",
		Attributes: map[string]schema.Attribute{
			"database": schema.StringAttribute{
				MarkdownDescription: "The name of the database the token is for.",
				Required:            true,
			},
			"database_id": schema.StringAttribute{
				MarkdownDescription: "Set it to `turso_database.<name>.id` when the database is created in the " +
					"same apply. The provider doesn't use the value: it is unknown until the database exists, which " +
					"makes Terraform wait for the database before minting the token.",
				Optional: true,
			},
			"authorization": schema.StringAttribute{
				MarkdownDescription: "`full-access` (the default) or `read-only`.",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.OneOf(turso.AuthorizationFullAccess, turso.AuthorizationReadOnly),
				},
			},
			"expiration": schema.StringAttribute{
				MarkdownDescription: "How long the token lives, like `30d`, `2w1d` or `12h30m`. " +
					"Defaults to `never`.",
				Optional: true,
			},
			"token": schema.StringAttribute{
				MarkdownDescription: "The token (a JWT). Clients send it as their auth token.",
				Computed:            true,
				Sensitive:           true,
			},
		},
	}
}

func (r *databaseTokenEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, resp.Diagnostics.AddError)
}

// Open mints the token. There is no Close: Turso has nothing to clean up.
func (r *databaseTokenEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	var data databaseTokenModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	token, err := r.client.CreateDatabaseToken(ctx, data.Database.ValueString(), turso.CreateDatabaseTokenInput{
		// ValueString gives "" for a null value, which means the API default.
		Authorization: data.Authorization.ValueString(),
		Expiration:    data.Expiration.ValueString(),
	})
	if turso.IsNotFound(err) {
		resp.Diagnostics.AddAttributeError(path.Root("database"), "Can't mint a database token",
			err.Error()+"\n\nIf this configuration creates the database, set database_id = turso_database.<name>.id "+
				"in the turso_database_token block, so Terraform mints the token after creating the database.")
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Can't mint a database token", err.Error())
		return
	}
	// The log names the database, never the token.
	tflog.Debug(ctx, "minted a Turso database token", map[string]any{"database": data.Database.ValueString()})

	data.Token = types.StringValue(token)
	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
}

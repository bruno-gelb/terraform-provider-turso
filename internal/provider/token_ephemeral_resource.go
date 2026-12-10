// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"maps"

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
	_ ephemeral.EphemeralResource              = &tokenEphemeralResource{}
	_ ephemeral.EphemeralResourceWithConfigure = &tokenEphemeralResource{}
)

// tokenEphemeralResource is the code behind both token resources,
// `ephemeral "turso_database_token"` and `ephemeral "turso_group_token"`.
// They differ only in what the token is for, which tokenKind describes.
//
// An ephemeral resource is the reason this provider exists. Terraform opens
// it during plan and apply, uses its result, and forgets it: the result is
// never written to the state or the plan file. Its value can only flow into
// places that are ephemeral too, such as a write-only attribute
// (`secret_string_wo` of aws_secretsmanager_secret_version), a provider
// block, or another ephemeral resource.
type tokenEphemeralResource struct {
	client *turso.Client
	kind   tokenKind
}

// tokenKind is what sets one token resource apart from the other.
type tokenKind struct {
	// name is "database" or "group". The resource is turso_<name>_token, and
	// its attribute <name> names the database or group.
	name string
	// description is the resource's documentation; targetDescription
	// documents the <name> attribute.
	description       string
	targetDescription string
	// extraAttributes are the attributes only this kind has, such as
	// database_id.
	extraAttributes map[string]schema.Attribute
	// mint calls the API.
	mint func(ctx context.Context, client *turso.Client, target string, in turso.TokenInput) (string, error)
	// notFoundHint is appended to the error when the database or group
	// doesn't exist.
	notFoundHint string
}

// tokenDescription builds the documentation both token resources share.
// intro opens it, invalidate is the CLI command that invalidates every
// token, and extra (which may be empty) closes it.
func tokenDescription(intro, kind, invalidate, extra string) string {
	description := intro + ", without storing it in the Terraform state or plan. " +
		"Needs Terraform 1.10 or later, or OpenTofu 1.11 or later.\n\n" +
		"Pass `token` to a write-only attribute, such as `secret_string_wo` of " +
		"`aws_secretsmanager_secret_version`, so it goes straight into a secret store.\n\n" +
		"Terraform opens ephemeral resources on every plan and apply, so **every run mints a new token**, " +
		"even when nothing uses it. Turso can't revoke a single token: each one stays valid until its " +
		"`expiration`, or until all tokens of the " + kind + " are invalidated (`" + invalidate + "`). " +
		"A token that is never stored anywhere can't leak, but set `expiration` where you can."
	if extra != "" {
		description += "\n\n" + extra
	}
	return description
}

func (r *tokenEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.kind.name + "_token"
}

func (r *tokenEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	attributes := map[string]schema.Attribute{
		r.kind.name: schema.StringAttribute{
			MarkdownDescription: r.kind.targetDescription,
			Required:            true,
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
	}
	maps.Copy(attributes, r.kind.extraAttributes)

	resp.Schema = schema.Schema{
		MarkdownDescription: r.kind.description,
		Attributes:          attributes,
	}
}

func (r *tokenEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, resp.Diagnostics.AddError)
}

// Open mints the token. There is no Close: Turso has nothing to clean up.
func (r *tokenEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	// The attributes are read one by one, not into a struct, because the
	// name of the first one depends on the kind.
	var target, authorization, expiration types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(r.kind.name), &target)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("authorization"), &authorization)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("expiration"), &expiration)...)
	if resp.Diagnostics.HasError() {
		return
	}

	token, err := r.kind.mint(ctx, r.client, target.ValueString(), turso.TokenInput{
		// ValueString gives "" for a null value, which means the API default.
		Authorization: authorization.ValueString(),
		Expiration:    expiration.ValueString(),
	})
	summary := "Can't mint a " + r.kind.name + " token"
	if turso.IsNotFound(err) {
		resp.Diagnostics.AddAttributeError(path.Root(r.kind.name), summary, err.Error()+r.kind.notFoundHint)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(summary, err.Error())
		return
	}
	// The log names the database or group, never the token.
	tflog.Debug(ctx, "minted a Turso "+r.kind.name+" token", map[string]any{r.kind.name: target.ValueString()})

	// The framework fills Result with the configuration before calling Open,
	// so only the token is left to set.
	resp.Diagnostics.Append(resp.Result.SetAttribute(ctx, path.Root("token"), types.StringValue(token))...)
}

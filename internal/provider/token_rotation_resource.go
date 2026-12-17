// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso"
)

// The token rotation resources are triggers, in the spirit of
// terraform_data: there is nothing to create or delete in Turso. Creating
// one, or changing its rotation, invalidates every token minted so far for
// the database (or group); removing it invalidates nothing. A trigger
// resource works in OpenTofu as well as Terraform, unlike Terraform
// actions.
//
// Mint the replacement token after the rotation in the same apply, or the
// rotation invalidates it too: depend on the rotation resource (an
// ephemeral token opened after it, or a secret version bumped after it).

var (
	_ resource.Resource              = &databaseTokenRotationResource{}
	_ resource.ResourceWithConfigure = &databaseTokenRotationResource{}
	_ resource.Resource              = &groupTokenRotationResource{}
	_ resource.ResourceWithConfigure = &groupTokenRotationResource{}
)

// NewDatabaseTokenRotationResource is listed in TursoProvider.Resources.
func NewDatabaseTokenRotationResource() resource.Resource {
	return &databaseTokenRotationResource{}
}

// NewGroupTokenRotationResource is listed in TursoProvider.Resources.
func NewGroupTokenRotationResource() resource.Resource {
	return &groupTokenRotationResource{}
}

type databaseTokenRotationResource struct {
	client *turso.Client
}

type groupTokenRotationResource struct {
	client *turso.Client
}

type databaseTokenRotationModel struct {
	ID       types.String `tfsdk:"id"`
	Database types.String `tfsdk:"database"`
	Rotation types.Int64  `tfsdk:"rotation"`
}

type groupTokenRotationModel struct {
	ID       types.String `tfsdk:"id"`
	Group    types.String `tfsdk:"group"`
	Rotation types.Int64  `tfsdk:"rotation"`
}

// rotationSchema is the schema both rotation resources share; only the
// target attribute's name and wording differ.
func rotationSchema(description, target, targetDescription string) schema.Schema {
	return schema.Schema{
		MarkdownDescription: description,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The " + target + " name, same as `" + target + "`.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			target: schema.StringAttribute{
				MarkdownDescription: targetDescription,
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"rotation": schema.Int64Attribute{
				MarkdownDescription: "Bump this number to invalidate every token minted so far. " +
					"Creating the resource invalidates them too, so add it before the first token " +
					"you mean to keep is minted, or mint a fresh one after it in the same apply.",
				Required:   true,
				Validators: []validator.Int64{int64validator.AtLeast(1)},
			},
		},
	}
}

func (r *databaseTokenRotationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_token_rotation"
}

func (r *databaseTokenRotationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = rotationSchema(
		"Invalidates every token of a Turso database at once, as a planned change: creating this "+
			"resource, or bumping `rotation`, calls the same endpoint as `turso db tokens invalidate`. "+
			"Turso can't revoke a single token, so this is the only way to cut off a leaked one.\n\n"+
			"**Every token minted before the rotation stops working**, including ones other tools "+
			"hold. Mint the replacement after this resource in the same apply (for example with "+
			"`depends_on`), or applications lose access until a new token reaches them.\n\n"+
			"Removing this resource invalidates nothing. There is nothing to import: `rotation` is "+
			"a counter that lives only in the state.",
		"database",
		"The name of the database whose tokens to invalidate. Changing it rotates the new "+
			"database's tokens instead (the old one's stay as they are).",
	)
}

func (r *databaseTokenRotationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, resp.Diagnostics.AddError)
}

func (r *databaseTokenRotationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan databaseTokenRotationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if diags := r.rotate(ctx, plan.Database.ValueString()); diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	plan.ID = plan.Database
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *databaseTokenRotationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan databaseTokenRotationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Only rotation can change in place (database forces a replacement),
	// so an update is always a bump, and a bump always rotates.
	if diags := r.rotate(ctx, plan.Database.ValueString()); diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	plan.ID = plan.Database
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *databaseTokenRotationResource) rotate(ctx context.Context, database string) diag.Diagnostics {
	var diags diag.Diagnostics
	if err := r.client.InvalidateDatabaseTokens(ctx, database); err != nil {
		diags.AddError("Can't invalidate the database tokens", err.Error())
	}
	return diags
}

func (r *databaseTokenRotationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state databaseTokenRotationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// rotation lives only in the state; all Read can check is that the
	// database is still there.
	if _, err := r.client.GetDatabase(ctx, state.Database.ValueString()); turso.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	} else if err != nil {
		resp.Diagnostics.AddError("Can't read the database", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete invalidates nothing: removing the trigger must not cut off the
// tokens applications are using.
func (r *databaseTokenRotationResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (r *groupTokenRotationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_group_token_rotation"
}

func (r *groupTokenRotationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = rotationSchema(
		"Invalidates every token of a Turso group at once, as a planned change: creating this "+
			"resource, or bumping `rotation`, calls the same endpoint as `turso group tokens invalidate`. "+
			"Turso can't revoke a single token, so this is the only way to cut off a leaked one.\n\n"+
			"**Every group token minted before the rotation stops working**, for every database in "+
			"the group, including ones other tools hold. Mint the replacement after this resource "+
			"in the same apply (for example with `depends_on`), or applications lose access until a "+
			"new token reaches them.\n\n"+
			"Removing this resource invalidates nothing. There is nothing to import: `rotation` is "+
			"a counter that lives only in the state.",
		"group",
		"The name of the group whose tokens to invalidate. Changing it rotates the new group's "+
			"tokens instead (the old one's stay as they are).",
	)
}

func (r *groupTokenRotationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, resp.Diagnostics.AddError)
}

func (r *groupTokenRotationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan groupTokenRotationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if diags := r.rotate(ctx, plan.Group.ValueString()); diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	plan.ID = plan.Group
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *groupTokenRotationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan groupTokenRotationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if diags := r.rotate(ctx, plan.Group.ValueString()); diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	plan.ID = plan.Group
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *groupTokenRotationResource) rotate(ctx context.Context, group string) diag.Diagnostics {
	var diags diag.Diagnostics
	if err := r.client.InvalidateGroupTokens(ctx, group); err != nil {
		diags.AddError("Can't invalidate the group tokens", err.Error())
	}
	return diags
}

func (r *groupTokenRotationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state groupTokenRotationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.GetGroup(ctx, state.Group.ValueString()); turso.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	} else if err != nil {
		resp.Diagnostics.AddError("Can't read the group", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete invalidates nothing: see the database resource's Delete.
func (r *groupTokenRotationResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

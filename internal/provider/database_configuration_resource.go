// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso"
)

var (
	_ resource.Resource                = &databaseConfigurationResource{}
	_ resource.ResourceWithConfigure   = &databaseConfigurationResource{}
	_ resource.ResourceWithImportState = &databaseConfigurationResource{}
)

// NewDatabaseConfigurationResource is listed in TursoProvider.Resources.
func NewDatabaseConfigurationResource() resource.Resource {
	return &databaseConfigurationResource{}
}

// databaseConfigurationResource is `resource "turso_database_configuration"`:
// the settings of a database that already exists. There is nothing to create
// or delete in Turso; "create" and "update" both change the settings.
type databaseConfigurationResource struct {
	client *turso.Client
}

type databaseConfigurationModel struct {
	ID               types.String `tfsdk:"id"`
	Database         types.String `tfsdk:"database"`
	DeleteProtection types.Bool   `tfsdk:"delete_protection"`
	BlockReads       types.Bool   `tfsdk:"block_reads"`
	BlockWrites      types.Bool   `tfsdk:"block_writes"`
	SizeLimit        types.Int64  `tfsdk:"size_limit"`
}

func (r *databaseConfigurationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_configuration"
}

func (r *databaseConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The settings of a Turso database: delete protection, blocked reads and writes, and " +
			"the size limit. Use one per database.\n\n" +
			"Settings left out of the configuration are turned off: `delete_protection`, `block_reads` and " +
			"`block_writes` default to `false`.\n\n" +
			"**Removing this resource changes nothing in Turso**: the database keeps its settings, delete " +
			"protection included. That is deliberate: `terraform destroy` must not be able to switch off the " +
			"protection of a production database on its way to deleting it. To delete a protected database, set " +
			"`delete_protection = false`, apply, then remove the database.\n\n" +
			"If the database is ever replaced (a new `name` or `group`), the new one starts with Turso's default " +
			"settings. Add `lifecycle { replace_triggered_by = [turso_database.<name>.id] }` to this resource so the " +
			"settings are applied again in the same run.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The database name, same as `database`.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"database": schema.StringAttribute{
				MarkdownDescription: "The name of the database to configure. Changing it moves the settings to " +
					"another database (the old one keeps its settings).",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"delete_protection": schema.BoolAttribute{
				MarkdownDescription: "Refuse to delete the database, from Terraform or anywhere else. " +
					"Defaults to `false`.",
				Optional: true,
				Computed: true, // required by the framework for a default
				Default:  booldefault.StaticBool(false),
			},
			"block_reads": schema.BoolAttribute{
				MarkdownDescription: "Refuse every read from the database. Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"block_writes": schema.BoolAttribute{
				MarkdownDescription: "Refuse every write to the database. Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"size_limit": schema.Int64Attribute{
				MarkdownDescription: "The maximum size of the database, in bytes. When left out, the current " +
					"limit stays as it is (`0` in the state means no limit).\n\n" +
					"Only older databases have a size limit: Turso refuses to set one on databases made on its " +
					"current platform (\"size_limit is not supported for db-api controlled databases\"). Leave it " +
					"out for those; the state shows `0`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				Validators:    []validator.Int64{int64validator.AtLeast(1)},
			},
		},
	}
}

func (r *databaseConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, resp.Diagnostics.AddError)
}

func (r *databaseConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan databaseConfigurationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state, diags := r.apply(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if state != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
}

func (r *databaseConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan databaseConfigurationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state, diags := r.apply(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if state != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
}

// apply sends the planned settings to Turso and reads them back.
func (r *databaseConfigurationResource) apply(ctx context.Context, plan databaseConfigurationModel) (*databaseConfigurationModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	name := plan.Database.ValueString()

	update := turso.DatabaseConfiguration{
		DeleteProtection: plan.DeleteProtection.ValueBoolPointer(),
		BlockReads:       plan.BlockReads.ValueBoolPointer(),
		BlockWrites:      plan.BlockWrites.ValueBoolPointer(),
	}
	// size_limit is only sent when it's a real limit. Unknown means "left out
	// of the configuration, keep whatever Turso has". 0 is what the state
	// holds for "no limit" (it comes back from the state on every update);
	// Turso refuses to set 0 ("size limit must be positive"), and new
	// databases refuse any size_limit at all.
	if !plan.SizeLimit.IsUnknown() && plan.SizeLimit.ValueInt64() > 0 {
		limit := strconv.FormatInt(plan.SizeLimit.ValueInt64(), 10)
		update.SizeLimit = &limit
	}

	if _, err := r.client.UpdateDatabaseConfiguration(ctx, name, update); err != nil {
		diags.AddError("Can't configure the database", err.Error())
		return nil, diags
	}

	// Read the settings back rather than trusting the PATCH answer, so the
	// state holds exactly what Turso has.
	cfg, err := r.client.GetDatabaseConfiguration(ctx, name)
	if err != nil {
		diags.AddError("Configured the database, but can't read the settings back", err.Error())
		return nil, diags
	}
	state := configurationModelFrom(name, cfg, plan.SizeLimit, &diags)
	return &state, diags
}

func (r *databaseConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state databaseConfigurationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := state.Database.ValueString()
	cfg, err := r.client.GetDatabaseConfiguration(ctx, name)
	if turso.IsNotFound(err) {
		// The database is gone, and its settings with it.
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Can't read the database settings", err.Error())
		return
	}

	newState := configurationModelFrom(name, cfg, state.SizeLimit, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

// Delete changes nothing in Turso: see the resource description for why.
func (r *databaseConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state databaseConfigurationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.DeleteProtection.ValueBool() {
		resp.Diagnostics.AddWarning("The database is still delete-protected",
			"Removing turso_database_configuration leaves the settings of "+state.Database.ValueString()+
				" as they are, so its delete protection stays on and Turso will refuse to delete it. "+
				"To delete it, set delete_protection = false and apply first.")
	}
}

// ImportState imports the settings of a database by its name:
// `terraform import turso_database_configuration.x <name>`.
func (r *databaseConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("database"), req, resp)
}

// configurationModelFrom converts the API's answer into the resource's
// model. fallbackSizeLimit is kept when Turso reports a size limit that
// isn't a plain number of bytes (one set with units outside Terraform).
func configurationModelFrom(name string, cfg *turso.DatabaseConfiguration, fallbackSizeLimit types.Int64, diags *diag.Diagnostics) databaseConfigurationModel {
	model := databaseConfigurationModel{
		ID:               types.StringValue(name),
		Database:         types.StringValue(name),
		DeleteProtection: types.BoolValue(boolValue(cfg.DeleteProtection)),
		BlockReads:       types.BoolValue(boolValue(cfg.BlockReads)),
		BlockWrites:      types.BoolValue(boolValue(cfg.BlockWrites)),
	}

	bytes, err := cfg.SizeLimitBytes()
	switch {
	case err == nil:
		model.SizeLimit = types.Int64Value(bytes)
	case fallbackSizeLimit.IsUnknown():
		model.SizeLimit = types.Int64Null()
	default:
		model.SizeLimit = fallbackSizeLimit
	}
	if err != nil {
		diags.AddWarning("Can't read the size limit",
			"Turso reports the size limit of "+name+" as "+strconv.Quote(*cfg.SizeLimit)+
				", not a number of bytes. Set size_limit in bytes to manage it from Terraform.")
	}
	return model
}

// boolValue reads an optional bool from the API; absent means false.
func boolValue(b *bool) bool {
	return b != nil && *b
}

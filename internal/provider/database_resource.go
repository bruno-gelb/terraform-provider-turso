// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso"
)

var (
	_ resource.Resource                = &databaseResource{}
	_ resource.ResourceWithConfigure   = &databaseResource{}
	_ resource.ResourceWithImportState = &databaseResource{}
)

// nameRegexp is Turso's rule for database names, from the API docs:
// lowercase letters, digits and dashes, at most 64 characters.
var nameRegexp = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// NewDatabaseResource is listed in TursoProvider.Resources.
func NewDatabaseResource() resource.Resource {
	return &databaseResource{}
}

// databaseResource is `resource "turso_database"`.
type databaseResource struct {
	client *turso.Client
}

// databaseResourceModel maps the resource's attributes onto Go.
type databaseResourceModel struct {
	ID            types.String `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	Group         types.String `tfsdk:"group"`
	Hostname      types.String `tfsdk:"hostname"`
	PrimaryRegion types.String `tfsdk:"primary_region"`
}

func (r *databaseResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database"
}

func (r *databaseResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	// Computed values that never change while the database lives: copy them
	// from the state into the plan, so the plan doesn't show them as
	// "(known after apply)" on every run.
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	// Turso can't rename a database or move it to another group, so a change
	// to either means a new database.
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}

	resp.Schema = schema.Schema{
		MarkdownDescription: "A Turso database. Its settings (delete protection, blocked reads and writes, size " +
			"limit) are a separate resource, `turso_database_configuration`, and its tokens come from the ephemeral " +
			"`turso_database_token`.\n\n" +
			"Changing `name` or `group` destroys the database and creates a new, empty one. To guard a database " +
			"with data in it, turn on `delete_protection` in `turso_database_configuration`, and consider " +
			"`lifecycle { prevent_destroy = true }` as well.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The database's UUID (`DbId` in the API).",
				Computed:            true,
				PlanModifiers:       keep,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The database name, unique in the organization: lowercase letters, digits and " +
					"dashes, at most 64 characters. Changing it forces a new database.",
				Required:      true,
				PlanModifiers: replace,
				Validators: []validator.String{
					stringvalidator.RegexMatches(nameRegexp, "must be lowercase letters, digits and dashes, at most 64 characters"),
				},
			},
			"group": schema.StringAttribute{
				MarkdownDescription: "The group to create the database in; it must already exist. The group decides " +
					"the database's location. Changing it forces a new database.",
				Required:      true,
				PlanModifiers: replace,
			},
			"hostname": schema.StringAttribute{
				MarkdownDescription: "The hostname clients connect to. The libSQL URL is `libsql://<hostname>`.",
				Computed:            true,
				PlanModifiers:       keep,
			},
			"primary_region": schema.StringAttribute{
				MarkdownDescription: "The code of the database's primary location, like `aws-eu-central-1`.",
				Computed:            true,
				PlanModifiers:       keep,
			},
		},
	}
}

func (r *databaseResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, resp.Diagnostics.AddError)
}

func (r *databaseResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan databaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreateDatabase(ctx, turso.CreateDatabaseInput{
		Name:  plan.Name.ValueString(),
		Group: plan.Group.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Can't create the database", err.Error())
		return
	}
	tflog.Info(ctx, "created a Turso database", map[string]any{"name": created.Name, "id": created.ID})

	plan.ID = types.StringValue(created.ID)
	plan.Hostname = types.StringValue(created.Hostname)
	plan.PrimaryRegion = types.StringNull()

	// The answer to a create leaves out the region, so read the database
	// back. If that fails, the database exists anyway: save what we know, so
	// Terraform keeps track of it (as tainted) instead of losing it.
	db, err := waitForDatabase(ctx, r.client, created.Name)
	if err != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
		resp.Diagnostics.AddError("Created the database, but can't read it back", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, databaseModelFrom(db))...)
}

// waitForDatabase reads a database just created. A brand-new database may
// not be readable for a moment, so a "not found" is retried for up to a
// minute.
func waitForDatabase(ctx context.Context, client *turso.Client, name string) (*turso.Database, error) {
	deadline := time.Now().Add(time.Minute)
	for {
		db, err := client.GetDatabase(ctx, name)
		if err == nil || !turso.IsNotFound(err) || time.Now().After(deadline) {
			return db, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func (r *databaseResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state databaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	db, err := r.client.GetDatabase(ctx, state.Name.ValueString())
	if turso.IsNotFound(err) {
		// Deleted outside Terraform: drop it from the state, and the next plan
		// will offer to create it again.
		tflog.Warn(ctx, "the database is gone, removing it from the state", map[string]any{"name": state.Name.ValueString()})
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Can't read the database", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, databaseModelFrom(db))...)
}

// Update is never called with a real change: every attribute either forces
// a new database or is computed. The framework still requires the method.
func (r *databaseResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan databaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *databaseResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state databaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteDatabase(ctx, state.Name.ValueString())
	if err == nil || turso.IsNotFound(err) {
		// Gone either way.
		return
	}

	detail := err.Error()
	var apiErr *turso.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode < 500 {
		detail += "\n\nIf the database has delete protection on, that is working as intended. To really delete " +
			"it, set delete_protection = false in its turso_database_configuration and apply first."
	}
	resp.Diagnostics.AddError("Can't delete the database", detail)
}

// ImportState lets `terraform import turso_database.x <name>` and `import`
// blocks bring in an existing database by its name. Read fills in the rest.
func (r *databaseResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("name"), req, resp)
}

// databaseModelFrom converts the API's answer into the resource's model.
func databaseModelFrom(db *turso.Database) databaseResourceModel {
	return databaseResourceModel{
		ID:            types.StringValue(db.ID),
		Name:          types.StringValue(db.Name),
		Group:         types.StringValue(db.Group),
		Hostname:      types.StringValue(db.Hostname),
		PrimaryRegion: types.StringValue(db.PrimaryRegion),
	}
}

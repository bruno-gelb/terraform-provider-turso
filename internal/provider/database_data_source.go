// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso"
)

var (
	_ datasource.DataSource              = &databaseDataSource{}
	_ datasource.DataSourceWithConfigure = &databaseDataSource{}
)

// NewDatabaseDataSource is listed in TursoProvider.DataSources.
func NewDatabaseDataSource() datasource.DataSource {
	return &databaseDataSource{}
}

// databaseDataSource is `data "turso_database"`: reads a database that
// Terraform doesn't manage (or that another configuration manages).
type databaseDataSource struct {
	client *turso.Client
}

type databaseDataSourceModel struct {
	Name             types.String `tfsdk:"name"`
	ID               types.String `tfsdk:"id"`
	Group            types.String `tfsdk:"group"`
	Hostname         types.String `tfsdk:"hostname"`
	PrimaryRegion    types.String `tfsdk:"primary_region"`
	DeleteProtection types.Bool   `tfsdk:"delete_protection"`
	BlockReads       types.Bool   `tfsdk:"block_reads"`
	BlockWrites      types.Bool   `tfsdk:"block_writes"`
}

func (d *databaseDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database"
}

func (d *databaseDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads an existing Turso database by name.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				MarkdownDescription: "The database name.",
				Required:            true,
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "The database's UUID.",
				Computed:            true,
			},
			"group": schema.StringAttribute{
				MarkdownDescription: "The group the database belongs to.",
				Computed:            true,
			},
			"hostname": schema.StringAttribute{
				MarkdownDescription: "The hostname clients connect to. The libSQL URL is `libsql://<hostname>`.",
				Computed:            true,
			},
			"primary_region": schema.StringAttribute{
				MarkdownDescription: "The code of the database's primary location, like `aws-eu-central-1`.",
				Computed:            true,
			},
			"delete_protection": schema.BoolAttribute{
				MarkdownDescription: "Whether Turso refuses to delete the database.",
				Computed:            true,
			},
			"block_reads": schema.BoolAttribute{
				MarkdownDescription: "Whether reads are blocked.",
				Computed:            true,
			},
			"block_writes": schema.BoolAttribute{
				MarkdownDescription: "Whether writes are blocked.",
				Computed:            true,
			},
		},
	}
}

func (d *databaseDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFrom(req.ProviderData, resp.Diagnostics.AddError)
}

func (d *databaseDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data databaseDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	db, err := d.client.GetDatabase(ctx, data.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Can't read the database", err.Error())
		return
	}

	data.ID = types.StringValue(db.ID)
	data.Group = types.StringValue(db.Group)
	data.Hostname = types.StringValue(db.Hostname)
	data.PrimaryRegion = types.StringValue(db.PrimaryRegion)
	data.DeleteProtection = types.BoolValue(db.DeleteProtected)
	data.BlockReads = types.BoolValue(db.BlockReads)
	data.BlockWrites = types.BoolValue(db.BlockWrites)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

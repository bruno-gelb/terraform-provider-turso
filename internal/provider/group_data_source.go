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
	_ datasource.DataSource              = &groupDataSource{}
	_ datasource.DataSourceWithConfigure = &groupDataSource{}
)

// NewGroupDataSource is listed in TursoProvider.DataSources.
func NewGroupDataSource() datasource.DataSource {
	return &groupDataSource{}
}

// groupDataSource is `data "turso_group"`. Groups are made by hand (the
// provider doesn't manage them yet); this reads one, to check it exists and
// where it lives before creating databases in it.
type groupDataSource struct {
	client *turso.Client
}

type groupDataSourceModel struct {
	Name             types.String `tfsdk:"name"`
	ID               types.String `tfsdk:"id"`
	PrimaryLocation  types.String `tfsdk:"primary_location"`
	DeleteProtection types.Bool   `tfsdk:"delete_protection"`
}

func (d *groupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_group"
}

func (d *groupDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads an existing Turso group by name. Every database lives in a group, which " +
			"decides its location.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				MarkdownDescription: "The group name.",
				Required:            true,
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "The group's UUID.",
				Computed:            true,
			},
			"primary_location": schema.StringAttribute{
				MarkdownDescription: "The code of the group's primary location, like `aws-eu-central-1`.",
				Computed:            true,
			},
			"delete_protection": schema.BoolAttribute{
				MarkdownDescription: "Whether Turso refuses to delete the group and its databases.",
				Computed:            true,
			},
		},
	}
}

func (d *groupDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFrom(req.ProviderData, resp.Diagnostics.AddError)
}

func (d *groupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data groupDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	group, err := d.client.GetGroup(ctx, data.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Can't read the group", err.Error())
		return
	}

	data.ID = types.StringValue(group.ID)
	data.PrimaryLocation = types.StringValue(group.Primary)
	data.DeleteProtection = types.BoolValue(group.DeleteProtected)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

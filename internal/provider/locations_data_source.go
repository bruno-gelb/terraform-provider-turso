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
	_ datasource.DataSource              = &locationsDataSource{}
	_ datasource.DataSourceWithConfigure = &locationsDataSource{}
)

// NewLocationsDataSource is listed in TursoProvider.DataSources.
func NewLocationsDataSource() datasource.DataSource {
	return &locationsDataSource{}
}

// locationsDataSource is `data "turso_locations"`: every location Turso
// offers.
type locationsDataSource struct {
	client *turso.Client
}

type locationsDataSourceModel struct {
	Locations types.Map `tfsdk:"locations"`
}

func (d *locationsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_locations"
}

func (d *locationsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the locations Turso offers.\n\n" +
			"Needs an organization-level API token: Turso refuses this list to tokens scoped to a group. " +
			"With a group token, write the location code (`aws-eu-central-1`) in the configuration instead.",
		Attributes: map[string]schema.Attribute{
			"locations": schema.MapAttribute{
				MarkdownDescription: "A map from location code (`aws-eu-central-1`) to its name " +
					"(`AWS EU Central (Frankfurt)`).",
				ElementType: types.StringType,
				Computed:    true,
			},
		},
	}
}

func (d *locationsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFrom(req.ProviderData, resp.Diagnostics.AddError)
}

func (d *locationsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	locations, err := d.client.ListLocations(ctx)
	if err != nil {
		detail := err.Error()
		if turso.IsForbidden(err) {
			// Seen with real group-scoped tokens: the list of locations is an
			// organization-level resource.
			detail += "\n\nTurso lists locations only to organization-level API tokens, and this token " +
				"seems to be scoped to a group. Use an organization token, or write the location code " +
				"(like aws-eu-central-1) in the configuration instead of reading it from turso_locations."
		}
		resp.Diagnostics.AddError("Can't list the locations", detail)
		return
	}

	value, diags := types.MapValueFrom(ctx, types.StringType, locations)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &locationsDataSourceModel{Locations: value})...)
}

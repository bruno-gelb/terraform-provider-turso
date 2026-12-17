// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

// Package provider is the Terraform side of the provider: the provider
// itself, its resources, ephemeral resources and data sources. Each one
// turns Terraform's plan and state into calls to the turso package.
package provider

import (
	"context"
	"fmt"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso"
)

// Environment variables the provider reads when its configuration leaves a
// setting out. TURSO_API_TOKEN is the same variable the turso CLI reads.
const (
	envAPIToken     = "TURSO_API_TOKEN"
	envOrganization = "TURSO_ORGANIZATION"
	envAPIURL       = "TURSO_API_URL"
)

// These lines fail to compile if TursoProvider stops implementing an
// interface, instead of failing at run time.
var (
	_ provider.Provider                       = &TursoProvider{}
	_ provider.ProviderWithEphemeralResources = &TursoProvider{}
)

// TursoProvider is the provider. Terraform creates it, calls Configure once
// with the `provider "turso" {}` block, then asks it for resources.
type TursoProvider struct {
	// version is the release version ("0.1.0"), "dev" for a local build and
	// "test" in tests.
	version string
}

// New returns a function that creates the provider; main.go and the tests
// hand it to the plugin server.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &TursoProvider{version: version}
	}
}

// tursoProviderModel maps the `provider "turso" {}` block onto Go. The
// `tfsdk` tags name the attributes in the schema below.
type tursoProviderModel struct {
	APIToken     types.String `tfsdk:"api_token"`
	Organization types.String `tfsdk:"organization"`
	APIURL       types.String `tfsdk:"api_url"`
}

func (p *TursoProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	// The prefix of every resource name: turso_database, turso_group...
	resp.TypeName = "turso"
	resp.Version = p.version
}

func (p *TursoProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages [Turso Cloud](https://turso.tech) databases through the " +
			"[Platform API](https://docs.turso.tech/api-reference). Its ephemeral `turso_database_token` mints " +
			"database tokens that never land in the Terraform state.",
		Attributes: map[string]schema.Attribute{
			"api_token": schema.StringAttribute{
				MarkdownDescription: "A Turso platform API token, ideally scoped to one organization or group " +
					"(the provider needs `read`, `db:create`, `db:delete`, `db:configure` and `db:mint-token`). " +
					"Defaults to the `" + envAPIToken + "` environment variable, which is the safer place for it.",
				Optional:  true,
				Sensitive: true,
			},
			"organization": schema.StringAttribute{
				MarkdownDescription: "The slug of the organization to manage, as in `turso org list`. " +
					"Defaults to the `" + envOrganization + "` environment variable.",
				Optional: true,
			},
			"api_url": schema.StringAttribute{
				MarkdownDescription: "The Platform API address. Defaults to the `" + envAPIURL + "` environment " +
					"variable, then to `" + turso.DefaultBaseURL + "`. Only tests need to change it.",
				Optional: true,
			},
		},
	}
}

// Configure builds the API client and hands it to every resource and data
// source, which receive it in their own Configure methods.
func (p *TursoProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config tursoProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A value can be unknown when it comes from a resource not created yet.
	// The client can't be built from a value that doesn't exist yet.
	for name, value := range map[string]types.String{
		"api_token":    config.APIToken,
		"organization": config.Organization,
		"api_url":      config.APIURL,
	} {
		if value.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Unknown "+name,
				"The provider can't be configured with a value known only after apply. "+
					"Set it to a static value or use the environment variable.")
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	token := valueOrEnv(config.APIToken, envAPIToken)
	organization := valueOrEnv(config.Organization, envOrganization)
	apiURL := valueOrEnv(config.APIURL, envAPIURL)

	if token == "" {
		resp.Diagnostics.AddAttributeError(path.Root("api_token"), "Missing Turso API token",
			"Set the "+envAPIToken+" environment variable (or api_token in the provider block) to a platform "+
				"API token. Create one with `turso auth api-tokens mint <name>`.")
	}
	if organization == "" {
		resp.Diagnostics.AddAttributeError(path.Root("organization"), "Missing Turso organization",
			"Set the "+envOrganization+" environment variable (or organization in the provider block) to "+
				"your organization's slug, as shown by `turso org list`.")
	}
	if resp.Diagnostics.HasError() {
		return
	}

	client, err := turso.New(turso.Config{
		Token:        token,
		Organization: organization,
		BaseURL:      apiURL,
		UserAgent: fmt.Sprintf("terraform-provider-turso/%s (+https://github.com/bruno-gelb/terraform-provider-turso) terraform/%s",
			p.version, req.TerraformVersion),
	})
	if err != nil {
		resp.Diagnostics.AddError("Can't create the Turso client", err.Error())
		return
	}

	// The token is deliberately left out of the log.
	tflog.Debug(ctx, "configured the Turso client", map[string]any{"organization": organization, "api_url": apiURL})

	resp.ResourceData = client
	resp.DataSourceData = client
	resp.EphemeralResourceData = client
}

func (p *TursoProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewDatabaseResource,
		NewDatabaseConfigurationResource,
		NewDatabaseTokenRotationResource,
		NewGroupTokenRotationResource,
	}
}

func (p *TursoProvider) EphemeralResources(_ context.Context) []func() ephemeral.EphemeralResource {
	return []func() ephemeral.EphemeralResource{
		NewDatabaseTokenEphemeralResource,
		NewGroupTokenEphemeralResource,
	}
}

func (p *TursoProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewDatabaseDataSource,
		NewGroupDataSource,
		NewLocationsDataSource,
	}
}

// valueOrEnv returns the configured value, or the environment variable when
// the configuration leaves it out.
func valueOrEnv(value types.String, envVar string) string {
	if !value.IsNull() {
		return value.ValueString()
	}
	return os.Getenv(envVar)
}

// clientFrom pulls the client out of the data Configure handed over. It
// returns nil before the provider is configured: Terraform asks resources
// for their schema (in `terraform validate`, for example) before that.
func clientFrom(providerData any, addError func(summary, detail string)) *turso.Client {
	if providerData == nil {
		return nil
	}
	client, ok := providerData.(*turso.Client)
	if !ok {
		addError("Unexpected provider data",
			fmt.Sprintf("Expected *turso.Client, got %T. This is a bug in the provider: please report it.", providerData))
		return nil
	}
	return client
}

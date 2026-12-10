// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package turso

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Database is a database as the API describes it
// (schema "Database" in the OpenAPI spec). The capitalized JSON names are
// Turso's, not a typo.
type Database struct {
	Name            string `json:"Name"`
	ID              string `json:"DbId"`
	Hostname        string `json:"Hostname"`
	Group           string `json:"group"`
	PrimaryRegion   string `json:"primaryRegion"`
	BlockReads      bool   `json:"block_reads"`
	BlockWrites     bool   `json:"block_writes"`
	DeleteProtected bool   `json:"delete_protection"`
}

// CreateDatabaseInput is the body of POST .../databases. Only the fields the
// provider sets are here; the API also takes a seed and an encryption key.
type CreateDatabaseInput struct {
	Name  string `json:"name"`
	Group string `json:"group"`
}

// CreateDatabase creates a database in an existing group. The answer only
// carries the name, ID and hostname; call GetDatabase for the rest.
func (c *Client) CreateDatabase(ctx context.Context, in CreateDatabaseInput) (*Database, error) {
	var resp struct {
		Database Database `json:"database"`
	}
	if err := c.do(ctx, http.MethodPost, c.orgPath("databases"), nil, in, &resp); err != nil {
		return nil, err
	}
	return &resp.Database, nil
}

// GetDatabase returns one database. A missing database gives an error for
// which IsNotFound is true.
func (c *Client) GetDatabase(ctx context.Context, name string) (*Database, error) {
	var resp struct {
		Database Database `json:"database"`
	}
	if err := c.do(ctx, http.MethodGet, c.orgPath("databases", name), nil, nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Database, nil
}

// ListDatabases returns every database in the organization.
func (c *Client) ListDatabases(ctx context.Context) ([]Database, error) {
	var resp struct {
		Databases []Database `json:"databases"`
	}
	if err := c.do(ctx, http.MethodGet, c.orgPath("databases"), nil, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Databases, nil
}

// DeleteDatabase deletes a database and all its data. Turso refuses while
// delete protection is on.
func (c *Client) DeleteDatabase(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodDelete, c.orgPath("databases", name), nil, nil, nil)
}

// DatabaseConfiguration holds a database's settings
// (schemas "DatabaseConfigurationInput" and "DatabaseConfigurationResponse").
//
// The fields are pointers so that an update can leave a setting out: the API
// only changes the fields present in the PATCH body, and nil fields are
// dropped from the JSON by `omitempty`.
type DatabaseConfiguration struct {
	// SizeLimit is the maximum size in bytes, as a decimal string. The API
	// also accepts units on input ("256mb"); the provider always sends bytes,
	// so what it reads back matches what it wrote.
	SizeLimit        *string `json:"size_limit,omitempty"`
	BlockReads       *bool   `json:"block_reads,omitempty"`
	BlockWrites      *bool   `json:"block_writes,omitempty"`
	DeleteProtection *bool   `json:"delete_protection,omitempty"`
}

// SizeLimitBytes parses SizeLimit. No limit (absent, empty or "0") is 0.
func (cfg *DatabaseConfiguration) SizeLimitBytes() (int64, error) {
	if cfg.SizeLimit == nil || strings.TrimSpace(*cfg.SizeLimit) == "" {
		return 0, nil
	}
	return strconv.ParseInt(strings.TrimSpace(*cfg.SizeLimit), 10, 64)
}

// GetDatabaseConfiguration returns a database's settings.
func (c *Client) GetDatabaseConfiguration(ctx context.Context, name string) (*DatabaseConfiguration, error) {
	var resp DatabaseConfiguration
	if err := c.do(ctx, http.MethodGet, c.orgPath("databases", name, "configuration"), nil, nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// UpdateDatabaseConfiguration changes the settings that are non-nil in
// update and returns the settings as they are afterwards.
func (c *Client) UpdateDatabaseConfiguration(ctx context.Context, name string, update DatabaseConfiguration) (*DatabaseConfiguration, error) {
	var resp DatabaseConfiguration
	if err := c.do(ctx, http.MethodPatch, c.orgPath("databases", name, "configuration"), nil, update, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// Token authorization levels, as the API spells them.
const (
	AuthorizationFullAccess = "full-access"
	AuthorizationReadOnly   = "read-only"
)

// CreateDatabaseTokenInput describes the token to mint.
type CreateDatabaseTokenInput struct {
	// Expiration is how long the token lives, like "2w1d30m". Empty means
	// the API default, "never".
	Expiration string
	// Authorization is AuthorizationFullAccess or AuthorizationReadOnly.
	// Empty means the API default, full access.
	Authorization string
}

// CreateDatabaseToken mints a token (a JWT) for connecting to one database.
//
// Turso keeps no list of minted tokens and can't revoke one alone: a token is
// valid until it expires, or until every token of the database is
// invalidated at once (`turso db tokens invalidate`).
func (c *Client) CreateDatabaseToken(ctx context.Context, database string, in CreateDatabaseTokenInput) (string, error) {
	query := url.Values{}
	if in.Expiration != "" {
		query.Set("expiration", in.Expiration)
	}
	if in.Authorization != "" {
		query.Set("authorization", in.Authorization)
	}

	var resp struct {
		JWT string `json:"jwt"`
	}
	if err := c.do(ctx, http.MethodPost, c.orgPath("databases", database, "auth", "tokens"), query, nil, &resp); err != nil {
		return "", err
	}
	return resp.JWT, nil
}

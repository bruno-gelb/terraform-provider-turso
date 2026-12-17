// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package turso

import (
	"context"
	"net/http"
	"net/url"
)

// Token authorization levels, as the API spells them.
const (
	AuthorizationFullAccess = "full-access"
	AuthorizationReadOnly   = "read-only"
)

// TokenInput describes the token to mint. Database and group tokens take the
// same options.
type TokenInput struct {
	// Expiration is how long the token lives, like "2w1d30m". Empty means
	// the API default, "never".
	Expiration string
	// Authorization is AuthorizationFullAccess or AuthorizationReadOnly.
	// Empty means the API default, full access.
	Authorization string
}

// CreateDatabaseToken mints a token (a JWT) for connecting to one database.
// A missing database gives an error for which IsNotFound is true.
//
// Turso keeps no list of minted tokens and can't revoke one alone: a token is
// valid until it expires, or until every token of the database is
// invalidated at once (`turso db tokens invalidate`).
func (c *Client) CreateDatabaseToken(ctx context.Context, database string, in TokenInput) (string, error) {
	return c.createToken(ctx, c.orgPath("databases", database, "auth", "tokens"), in)
}

// CreateGroupToken mints a token (a JWT) that connects to every database in
// a group. A missing group gives an error for which IsNotFound is true.
//
// Like a database token, it can't be revoked alone: it is valid until it
// expires, or until every token of the group is invalidated at once
// (`turso group tokens invalidate`).
func (c *Client) CreateGroupToken(ctx context.Context, group string, in TokenInput) (string, error) {
	return c.createToken(ctx, c.orgPath("groups", group, "auth", "tokens"), in)
}

// InvalidateDatabaseTokens invalidates every token minted so far for one
// database (`turso db tokens invalidate`). Tokens minted afterwards work;
// there is no way to revoke just one. A missing database gives an error for
// which IsNotFound is true.
func (c *Client) InvalidateDatabaseTokens(ctx context.Context, database string) error {
	return c.invalidateTokens(ctx, c.orgPath("databases", database, "auth", "rotate"))
}

// InvalidateGroupTokens invalidates every token minted so far for one group
// (`turso group tokens invalidate`), for every database in it. A missing
// group gives an error for which IsNotFound is true.
func (c *Client) InvalidateGroupTokens(ctx context.Context, group string) error {
	return c.invalidateTokens(ctx, c.orgPath("groups", group, "auth", "rotate"))
}

// invalidateTokens sends what both rotate endpoints take: no body, and
// nothing the provider needs back.
func (c *Client) invalidateTokens(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodPost, path, nil, nil, nil)
}

// createToken sends what both token endpoints share: the options as query
// parameters, no body, and {"jwt": "..."} back.
func (c *Client) createToken(ctx context.Context, path string, in TokenInput) (string, error) {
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
	if err := c.do(ctx, http.MethodPost, path, query, nil, &resp); err != nil {
		return "", err
	}
	return resp.JWT, nil
}

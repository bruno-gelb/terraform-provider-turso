// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package turso

import (
	"context"
	"net/http"
)

// Group is a group of databases that share a location and settings
// (schema "BaseGroup" in the OpenAPI spec). Every database lives in a group.
type Group struct {
	Name string `json:"name"`
	ID   string `json:"uuid"`
	// Primary is the code of the group's primary location, like
	// "aws-eu-central-1".
	Primary         string `json:"primary"`
	DeleteProtected bool   `json:"delete_protection"`
}

// GetGroup returns one group. A missing group gives an error for which
// IsNotFound is true.
func (c *Client) GetGroup(ctx context.Context, name string) (*Group, error) {
	var resp struct {
		Group Group `json:"group"`
	}
	if err := c.do(ctx, http.MethodGet, c.orgPath("groups", name), nil, nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Group, nil
}

// ListGroups returns every group in the organization.
func (c *Client) ListGroups(ctx context.Context) ([]Group, error) {
	var resp struct {
		Groups []Group `json:"groups"`
	}
	if err := c.do(ctx, http.MethodGet, c.orgPath("groups"), nil, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Groups, nil
}

// ListLocations returns every location Turso offers, as a map from location
// code ("aws-eu-central-1") to a readable name ("AWS EU Central (Frankfurt)").
// It isn't tied to an organization.
func (c *Client) ListLocations(ctx context.Context) (map[string]string, error) {
	var resp struct {
		Locations map[string]string `json:"locations"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/locations", nil, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Locations, nil
}

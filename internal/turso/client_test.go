// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

package turso_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso"
	"github.com/bruno-gelb/terraform-provider-turso/internal/turso/tursotest"
)

// newClient returns a client for the fake API.
func newClient(t *testing.T, server *tursotest.Server) *turso.Client {
	t.Helper()
	c, err := turso.New(turso.Config{
		Token:        tursotest.Token,
		Organization: tursotest.Organization,
		BaseURL:      server.URL,
		Backoff:      time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewRequiresTokenAndOrganization(t *testing.T) {
	if _, err := turso.New(turso.Config{Organization: "o"}); err == nil {
		t.Error("New without a token: want an error")
	}
	if _, err := turso.New(turso.Config{Token: "t"}); err == nil {
		t.Error("New without an organization: want an error")
	}
}

func TestDatabaseLifecycle(t *testing.T) {
	ctx := context.Background()
	server := tursotest.NewServer(t)
	c := newClient(t, server)

	created, err := c.CreateDatabase(ctx, turso.CreateDatabaseInput{Name: "app", Group: "default"})
	if err != nil {
		t.Fatalf("CreateDatabase: %v", err)
	}
	if created.ID == "" || created.Hostname == "" {
		t.Errorf("CreateDatabase returned %+v, want an ID and a hostname", created)
	}

	got, err := c.GetDatabase(ctx, "app")
	if err != nil {
		t.Fatalf("GetDatabase: %v", err)
	}
	if got.ID != created.ID || got.Group != "default" || got.PrimaryRegion != "aws-eu-central-1" {
		t.Errorf("GetDatabase returned %+v", got)
	}

	all, err := c.ListDatabases(ctx)
	if err != nil || len(all) != 1 {
		t.Errorf("ListDatabases = %v, %v; want one database", all, err)
	}

	if err := c.DeleteDatabase(ctx, "app"); err != nil {
		t.Fatalf("DeleteDatabase: %v", err)
	}
	if _, err := c.GetDatabase(ctx, "app"); !turso.IsNotFound(err) {
		t.Errorf("GetDatabase after delete: got %v, want a not-found error", err)
	}
}

func TestCreateDatabaseErrors(t *testing.T) {
	ctx := context.Background()
	server := tursotest.NewServer(t)
	c := newClient(t, server)

	_, err := c.CreateDatabase(ctx, turso.CreateDatabaseInput{Name: "app", Group: "no-such-group"})
	if err == nil || !strings.Contains(err.Error(), "group not found") {
		t.Errorf("create in a missing group: got %v, want 'group not found'", err)
	}

	if _, err := c.CreateDatabase(ctx, turso.CreateDatabaseInput{Name: "app", Group: "default"}); err != nil {
		t.Fatal(err)
	}
	_, err = c.CreateDatabase(ctx, turso.CreateDatabaseInput{Name: "app", Group: "default"})
	if err == nil || !strings.Contains(err.Error(), "409") {
		t.Errorf("create twice: got %v, want a 409 conflict", err)
	}
}

func TestConfiguration(t *testing.T) {
	ctx := context.Background()
	server := tursotest.NewServer(t)
	c := newClient(t, server)
	if _, err := c.CreateDatabase(ctx, turso.CreateDatabaseInput{Name: "app", Group: "default"}); err != nil {
		t.Fatal(err)
	}

	on, limit := true, "1048576"
	updated, err := c.UpdateDatabaseConfiguration(ctx, "app", turso.DatabaseConfiguration{
		DeleteProtection: &on,
		SizeLimit:        &limit,
	})
	if err != nil {
		t.Fatalf("UpdateDatabaseConfiguration: %v", err)
	}
	if !*updated.DeleteProtection || *updated.BlockReads {
		t.Errorf("after update: %+v", updated)
	}
	if bytes, err := updated.SizeLimitBytes(); err != nil || bytes != 1048576 {
		t.Errorf("SizeLimitBytes = %d, %v; want 1048576", bytes, err)
	}

	// Delete protection must stop a delete.
	if err := c.DeleteDatabase(ctx, "app"); err == nil {
		t.Error("deleting a protected database: want an error")
	}

	// A field left nil is left alone.
	off := false
	updated, err = c.UpdateDatabaseConfiguration(ctx, "app", turso.DatabaseConfiguration{BlockWrites: &off})
	if err != nil {
		t.Fatal(err)
	}
	if !*updated.DeleteProtection {
		t.Error("a PATCH without delete_protection turned it off")
	}
}

func TestSizeLimitBytesWithoutALimit(t *testing.T) {
	for _, raw := range []string{"", "0", " "} {
		cfg := turso.DatabaseConfiguration{SizeLimit: &raw}
		if got, err := cfg.SizeLimitBytes(); err != nil || got != 0 {
			t.Errorf("SizeLimitBytes(%q) = %d, %v; want 0", raw, got, err)
		}
	}
	if got, err := (&turso.DatabaseConfiguration{}).SizeLimitBytes(); err != nil || got != 0 {
		t.Errorf("SizeLimitBytes(nil) = %d, %v; want 0", got, err)
	}
}

func TestCreateDatabaseToken(t *testing.T) {
	ctx := context.Background()
	server := tursotest.NewServer(t)
	c := newClient(t, server)
	if _, err := c.CreateDatabase(ctx, turso.CreateDatabaseInput{Name: "app", Group: "default"}); err != nil {
		t.Fatal(err)
	}

	token, err := c.CreateDatabaseToken(ctx, "app", turso.TokenInput{
		Expiration:    "1d",
		Authorization: turso.AuthorizationReadOnly,
	})
	if err != nil {
		t.Fatalf("CreateDatabaseToken: %v", err)
	}
	if want := "fake-jwt.app.read-only.1d.1"; token != want {
		t.Errorf("token = %q, want %q", token, want)
	}

	if _, err := c.CreateDatabaseToken(ctx, "missing", turso.TokenInput{}); !turso.IsNotFound(err) {
		t.Errorf("token for a missing database: got %v, want not found", err)
	}
}

func TestCreateGroupToken(t *testing.T) {
	ctx := context.Background()
	server := tursotest.NewServer(t)
	c := newClient(t, server)

	// No options: the API defaults, full access and no expiration.
	token, err := c.CreateGroupToken(ctx, "default", turso.TokenInput{})
	if err != nil {
		t.Fatalf("CreateGroupToken: %v", err)
	}
	if want := "fake-group-jwt.default.full-access.never.1"; token != want {
		t.Errorf("token = %q, want %q", token, want)
	}
	if got := server.GroupTokensMinted("default"); got != 1 {
		t.Errorf("GroupTokensMinted = %d, want 1", got)
	}

	if _, err := c.CreateGroupToken(ctx, "missing", turso.TokenInput{}); !turso.IsNotFound(err) {
		t.Errorf("token for a missing group: got %v, want not found", err)
	}
}

func TestInvalidateTokens(t *testing.T) {
	ctx := context.Background()
	server := tursotest.NewServer(t)
	c := newClient(t, server)
	if _, err := c.CreateDatabase(ctx, turso.CreateDatabaseInput{Name: "app", Group: "default"}); err != nil {
		t.Fatal(err)
	}

	if err := c.InvalidateDatabaseTokens(ctx, "app"); err != nil {
		t.Fatalf("InvalidateDatabaseTokens: %v", err)
	}
	if got := server.TokensInvalidated("app"); got != 1 {
		t.Errorf("TokensInvalidated = %d, want 1", got)
	}
	if err := c.InvalidateDatabaseTokens(ctx, "missing"); !turso.IsNotFound(err) {
		t.Errorf("invalidate a missing database: got %v, want not found", err)
	}

	if err := c.InvalidateGroupTokens(ctx, "default"); err != nil {
		t.Fatalf("InvalidateGroupTokens: %v", err)
	}
	if got := server.GroupTokensInvalidated("default"); got != 1 {
		t.Errorf("GroupTokensInvalidated = %d, want 1", got)
	}
	if err := c.InvalidateGroupTokens(ctx, "missing"); !turso.IsNotFound(err) {
		t.Errorf("invalidate a missing group: got %v, want not found", err)
	}
}

func TestGroupsAndLocations(t *testing.T) {
	ctx := context.Background()
	server := tursotest.NewServer(t)
	c := newClient(t, server)

	g, err := c.GetGroup(ctx, "default")
	if err != nil || g.Primary != "aws-eu-central-1" || g.ID == "" {
		t.Errorf("GetGroup = %+v, %v", g, err)
	}
	if _, err := c.GetGroup(ctx, "nope"); !turso.IsNotFound(err) {
		t.Errorf("GetGroup(nope): got %v, want not found", err)
	}
	groups, err := c.ListGroups(ctx)
	if err != nil || len(groups) != 1 {
		t.Errorf("ListGroups = %v, %v", groups, err)
	}
	locations, err := c.ListLocations(ctx)
	if err != nil || locations["aws-eu-central-1"] == "" {
		t.Errorf("ListLocations = %v, %v", locations, err)
	}
}

func TestWrongTokenIsAnAPIError(t *testing.T) {
	server := tursotest.NewServer(t)
	c, err := turso.New(turso.Config{Token: "wrong", Organization: tursotest.Organization, BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetDatabase(context.Background(), "app")
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("got %v, want a 401", err)
	}
	if strings.Contains(err.Error(), "wrong") {
		t.Error("the error message leaks the token")
	}
}

// flakyServer answers the first `failures` requests with `status`, then 200.
func flakyServer(t *testing.T, status, failures int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if int(calls.Add(1)) <= failures {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"try again"}`))
			return
		}
		_, _ = w.Write([]byte(`{"database":{"Name":"app","jwt":"x"},"jwt":"x"}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func clientFor(t *testing.T, url string) *turso.Client {
	t.Helper()
	c, err := turso.New(turso.Config{Token: "t", Organization: "o", BaseURL: url, Backoff: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRetries(t *testing.T) {
	ctx := context.Background()

	t.Run("GET retries a 503", func(t *testing.T) {
		srv, calls := flakyServer(t, http.StatusServiceUnavailable, 2)
		if _, err := clientFor(t, srv.URL).GetDatabase(ctx, "app"); err != nil {
			t.Fatalf("got %v, want success after retries", err)
		}
		if calls.Load() != 3 {
			t.Errorf("calls = %d, want 3", calls.Load())
		}
	})

	t.Run("GET gives up after four attempts", func(t *testing.T) {
		srv, calls := flakyServer(t, http.StatusBadGateway, 100)
		if _, err := clientFor(t, srv.URL).GetDatabase(ctx, "app"); err == nil {
			t.Fatal("want an error")
		}
		if calls.Load() != 4 {
			t.Errorf("calls = %d, want 4", calls.Load())
		}
	})

	t.Run("POST does not retry a 500", func(t *testing.T) {
		srv, calls := flakyServer(t, http.StatusInternalServerError, 1)
		_, err := clientFor(t, srv.URL).CreateDatabase(ctx, turso.CreateDatabaseInput{Name: "app", Group: "g"})
		if err == nil {
			t.Fatal("want an error")
		}
		if calls.Load() != 1 {
			t.Errorf("calls = %d, want 1", calls.Load())
		}
	})

	t.Run("POST retries a 429", func(t *testing.T) {
		srv, calls := flakyServer(t, http.StatusTooManyRequests, 1)
		if _, err := clientFor(t, srv.URL).CreateDatabaseToken(ctx, "app", turso.TokenInput{}); err != nil {
			t.Fatalf("got %v, want success after a retry", err)
		}
		if calls.Load() != 2 {
			t.Errorf("calls = %d, want 2", calls.Load())
		}
	})

	t.Run("a 404 is not retried", func(t *testing.T) {
		srv, calls := flakyServer(t, http.StatusNotFound, 100)
		if _, err := clientFor(t, srv.URL).GetDatabase(ctx, "app"); !turso.IsNotFound(err) {
			t.Fatalf("got %v, want not found", err)
		}
		if calls.Load() != 1 {
			t.Errorf("calls = %d, want 1", calls.Load())
		}
	})
}

func TestNamesAreEscapedInPaths(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)

	_, _ = clientFor(t, srv.URL).GetDatabase(context.Background(), "../groups/x?y")
	if want := "/v1/organizations/o/databases/..%2Fgroups%2Fx%3Fy"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
}

// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

// Package tursotest is a fake Turso Platform API for tests: an in-memory
// HTTP server that answers the endpoints the provider uses, the way the
// OpenAPI spec says the real one does.
//
// It lets the unit tests run the whole provider through real Terraform
// commands (plan, apply, import, destroy) without a Turso account.
package tursotest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"sync"
)

// The credentials the fake accepts. Anything else gets a 401 or a 404.
//
// GroupToken acts like a token scoped to a group: it works for databases,
// but Turso refuses it on organization-level endpoints such as
// GET /v1/locations (checked against the real API on 2026-12-10).
const (
	Token        = "test-platform-token"
	GroupToken   = "test-group-token"
	Organization = "test-org"
)

// Server is the fake API. Start one with NewServer; it stops itself when the
// test ends.
type Server struct {
	// URL is the base URL to give the client or the provider's api_url.
	URL string

	mu        sync.Mutex
	groups    map[string]group
	databases map[string]*database
	nextID    int
	// tokensMinted and groupTokensMinted count the tokens minted, per
	// database and per group; the invalidated pair counts rotations.
	tokensMinted           map[string]int
	groupTokensMinted      map[string]int
	tokensInvalidated      map[string]int
	groupTokensInvalidated map[string]int
}

type group struct {
	Name            string `json:"name"`
	UUID            string `json:"uuid"`
	Primary         string `json:"primary"`
	DeleteProtected bool   `json:"delete_protection"`
}

type database struct {
	Name             string `json:"Name"`
	DbID             string `json:"DbId"`
	Hostname         string `json:"Hostname"`
	Group            string `json:"group"`
	PrimaryRegion    string `json:"primaryRegion"`
	BlockReads       bool   `json:"block_reads"`
	BlockWrites      bool   `json:"block_writes"`
	DeleteProtection bool   `json:"delete_protection"`
	sizeLimit        string
}

// Locations is what GET /v1/locations returns.
var Locations = map[string]string{
	"aws-eu-central-1": "AWS EU Central (Frankfurt)",
	"aws-us-east-1":    "AWS US East (Virginia)",
}

// Names may hold lowercase letters, digits and dashes, up to 64 characters,
// as the spec says.
var validName = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// NewServer starts a fake API with one group, "default", in Frankfurt.
func NewServer(t interface {
	Helper()
	Cleanup(func())
}) *Server {
	t.Helper()

	s := &Server{
		groups:                 map[string]group{},
		databases:              map[string]*database{},
		tokensMinted:           map[string]int{},
		groupTokensMinted:      map[string]int{},
		tokensInvalidated:      map[string]int{},
		groupTokensInvalidated: map[string]int{},
	}
	s.AddGroup("default", "aws-eu-central-1")

	mux := http.NewServeMux()
	org := "/v1/organizations/{org}"
	mux.HandleFunc("GET /v1/locations", orgLevel(s.listLocations))
	mux.HandleFunc("GET "+org+"/groups", s.inOrg(s.listGroups))
	mux.HandleFunc("GET "+org+"/groups/{group}", s.inOrg(s.getGroup))
	mux.HandleFunc("POST "+org+"/groups/{group}/auth/tokens", s.inOrg(s.createGroupToken))
	mux.HandleFunc("POST "+org+"/groups/{group}/auth/rotate", s.inOrg(s.rotateGroupTokens))
	mux.HandleFunc("GET "+org+"/databases", s.inOrg(s.listDatabases))
	mux.HandleFunc("POST "+org+"/databases", s.inOrg(s.createDatabase))
	mux.HandleFunc("GET "+org+"/databases/{db}", s.inOrg(s.withDatabase(s.getDatabase)))
	mux.HandleFunc("DELETE "+org+"/databases/{db}", s.inOrg(s.withDatabase(s.deleteDatabase)))
	mux.HandleFunc("GET "+org+"/databases/{db}/configuration", s.inOrg(s.withDatabase(s.getConfiguration)))
	mux.HandleFunc("PATCH "+org+"/databases/{db}/configuration", s.inOrg(s.withDatabase(s.patchConfiguration)))
	mux.HandleFunc("POST "+org+"/databases/{db}/auth/tokens", s.inOrg(s.withDatabase(s.createToken)))
	mux.HandleFunc("POST "+org+"/databases/{db}/auth/rotate", s.inOrg(s.withDatabase(s.rotateTokens)))

	httpServer := httptest.NewServer(s.authenticated(mux))
	t.Cleanup(httpServer.Close)
	s.URL = httpServer.URL
	return s
}

// AddGroup adds a group, as if made in the Turso dashboard.
func (s *Server) AddGroup(name, location string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groups[name] = group{Name: name, UUID: s.newID(), Primary: location}
}

// HasDatabase reports whether a database exists, for test assertions.
func (s *Server) HasDatabase(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.databases[name]
	return ok
}

// SetDeleteProtection changes a database's delete protection behind
// Terraform's back, to test how the provider handles drift.
func (s *Server) SetDeleteProtection(name string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.databases[name].DeleteProtection = on
}

// DeleteDatabaseOutOfBand removes a database behind Terraform's back.
func (s *Server) DeleteDatabaseOutOfBand(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.databases, name)
}

// TokensMinted returns how many tokens were minted for a database.
func (s *Server) TokensMinted(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tokensMinted[name]
}

// GroupTokensMinted returns how many tokens were minted for a group.
func (s *Server) GroupTokensMinted(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.groupTokensMinted[name]
}

// TokensInvalidated returns how many times a database's tokens were
// invalidated.
func (s *Server) TokensInvalidated(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tokensInvalidated[name]
}

// GroupTokensInvalidated returns how many times a group's tokens were
// invalidated.
func (s *Server) GroupTokensInvalidated(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.groupTokensInvalidated[name]
}

// newID makes a UUID-shaped ID. The caller holds s.mu.
func (s *Server) newID() string {
	s.nextID++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", s.nextID)
}

// --- middleware ---

func (s *Server) authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer " + Token, "Bearer " + GroupToken:
			next.ServeHTTP(w, r)
		default:
			writeError(w, http.StatusUnauthorized, "invalid token")
		}
	})
}

// orgLevel marks an endpoint that a group-scoped token may not use. The
// error text is the real API's.
func orgLevel(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer "+GroupToken {
			writeError(w, http.StatusForbidden, "group-scoped token cannot access org-level resources")
			return
		}
		next(w, r)
	}
}

func (s *Server) inOrg(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("org") != Organization {
			writeError(w, http.StatusNotFound, "organization not found")
			return
		}
		next(w, r)
	}
}

// withDatabase looks up {db} and answers 404 when it doesn't exist. It holds
// the lock while the handler runs.
func (s *Server) withDatabase(next func(http.ResponseWriter, *http.Request, *database)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		name := r.PathValue("db")
		db, ok := s.databases[name]
		if !ok {
			writeError(w, http.StatusNotFound, "could not find database with name "+name+": record not found")
			return
		}
		next(w, r, db)
	}
}

// --- handlers ---

func (s *Server) listLocations(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{"locations": Locations})
}

func (s *Server) listGroups(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	groups := []group{}
	for _, g := range s.groups {
		groups = append(groups, g)
	}
	writeJSON(w, map[string]any{"groups": groups})
}

func (s *Server) getGroup(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups[r.PathValue("group")]
	if !ok {
		writeError(w, http.StatusNotFound, "group not found")
		return
	}
	writeJSON(w, map[string]any{"group": g})
}

func (s *Server) listDatabases(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dbs := []*database{}
	for _, db := range s.databases {
		dbs = append(dbs, db)
	}
	writeJSON(w, map[string]any{"databases": dbs})
}

func (s *Server) createDatabase(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string `json:"name"`
		Group string `json:"group"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !validName.MatchString(in.Name) {
		writeError(w, http.StatusBadRequest, "invalid database name")
		return
	}
	g, ok := s.groups[in.Group]
	if !ok {
		writeError(w, http.StatusBadRequest, "group not found")
		return
	}
	if _, exists := s.databases[in.Name]; exists {
		writeError(w, http.StatusConflict, "database with name "+in.Name+" already exists")
		return
	}

	db := &database{
		Name:          in.Name,
		DbID:          s.newID(),
		Hostname:      in.Name + "-" + Organization + ".aws-eu-central-1.turso.io",
		Group:         g.Name,
		PrimaryRegion: g.Primary,
	}
	s.databases[in.Name] = db
	// Like the real API, the answer to a create carries only these three.
	writeJSON(w, map[string]any{"database": map[string]string{
		"DbId": db.DbID, "Hostname": db.Hostname, "Name": db.Name,
	}})
}

func (s *Server) getDatabase(w http.ResponseWriter, _ *http.Request, db *database) {
	writeJSON(w, map[string]any{"database": db})
}

func (s *Server) deleteDatabase(w http.ResponseWriter, _ *http.Request, db *database) {
	if db.DeleteProtection {
		// Status and text as the real API answers (checked 2026-12-10).
		writeError(w, http.StatusForbidden, "database "+db.Name+" is delete-protected and cannot be deleted")
		return
	}
	delete(s.databases, db.Name)
	writeJSON(w, map[string]any{"database": db.Name})
}

func (s *Server) configurationOf(db *database) map[string]any {
	return map[string]any{
		"size_limit":        db.sizeLimit,
		"block_reads":       db.BlockReads,
		"block_writes":      db.BlockWrites,
		"delete_protection": db.DeleteProtection,
		"allow_attach":      false,
	}
}

func (s *Server) getConfiguration(w http.ResponseWriter, _ *http.Request, db *database) {
	writeJSON(w, s.configurationOf(db))
}

func (s *Server) patchConfiguration(w http.ResponseWriter, r *http.Request, db *database) {
	var in struct {
		SizeLimit        *string `json:"size_limit"`
		BlockReads       *bool   `json:"block_reads"`
		BlockWrites      *bool   `json:"block_writes"`
		DeleteProtection *bool   `json:"delete_protection"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	// The fake accepts size_limit, like older Turso databases do. Databases
	// made on Turso's current platform refuse it with a 400 ("size_limit is
	// not supported for db-api controlled databases"; seen 2026-12-10).
	if in.SizeLimit != nil {
		limit, err := strconv.ParseInt(*in.SizeLimit, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid size_limit")
			return
		}
		if limit <= 0 {
			// The real API's answer to "0".
			writeError(w, http.StatusBadRequest, "size limit must be positive")
			return
		}
		db.sizeLimit = *in.SizeLimit
	}
	if in.BlockReads != nil {
		db.BlockReads = *in.BlockReads
	}
	if in.BlockWrites != nil {
		db.BlockWrites = *in.BlockWrites
	}
	if in.DeleteProtection != nil {
		db.DeleteProtection = *in.DeleteProtection
	}
	writeJSON(w, s.configurationOf(db))
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request, db *database) {
	authorization, expiration, ok := tokenOptions(w, r)
	if !ok {
		return
	}
	s.tokensMinted[db.Name]++
	writeToken(w, "fake-jwt", db.Name, authorization, expiration, s.tokensMinted[db.Name])
}

func (s *Server) rotateTokens(w http.ResponseWriter, _ *http.Request, db *database) {
	s.tokensInvalidated[db.Name]++
	writeJSON(w, map[string]any{})
}

func (s *Server) rotateGroupTokens(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := r.PathValue("group")
	if _, ok := s.groups[name]; !ok {
		writeError(w, http.StatusNotFound, "group not found")
		return
	}
	s.groupTokensInvalidated[name]++
	writeJSON(w, map[string]any{})
}

func (s *Server) createGroupToken(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := r.PathValue("group")
	if _, ok := s.groups[name]; !ok {
		// The real API's answer, as its spec gives it.
		writeError(w, http.StatusNotFound, "group not found")
		return
	}
	authorization, expiration, ok := tokenOptions(w, r)
	if !ok {
		return
	}
	s.groupTokensMinted[name]++
	writeToken(w, "fake-group-jwt", name, authorization, expiration, s.groupTokensMinted[name])
}

// tokenOptions reads the query parameters both token endpoints take, with
// the API's defaults. It answers 400 itself and returns ok = false when they
// are invalid.
func tokenOptions(w http.ResponseWriter, r *http.Request) (authorization, expiration string, ok bool) {
	authorization = r.URL.Query().Get("authorization")
	if authorization == "" {
		authorization = "full-access"
	}
	if authorization != "full-access" && authorization != "read-only" {
		writeError(w, http.StatusBadRequest, "invalid authorization")
		return "", "", false
	}
	expiration = r.URL.Query().Get("expiration")
	if expiration == "" {
		expiration = "never"
	}
	return authorization, expiration, true
}

// writeToken answers with a fake token that is readable on purpose,
// "<prefix>.<name>.<authorization>.<expiration>.<count>", so tests can check
// what the provider asked for.
func writeToken(w http.ResponseWriter, prefix, name, authorization, expiration string, count int) {
	writeJSON(w, map[string]string{
		"jwt": fmt.Sprintf("%s.%s.%s.%s.%d", prefix, name, authorization, expiration, count),
	})
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

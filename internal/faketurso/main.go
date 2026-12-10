// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

// Command faketurso runs the fake Turso API from the tursotest package on
// localhost, to try the provider by hand without a Turso account:
//
//	go run ./internal/faketurso
//
// It prints the URL, token and organization to give the provider, and keeps
// everything in memory until stopped with Ctrl-C.
package main

import (
	"fmt"
	"os"
	"os/signal"

	"github.com/bruno-gelb/terraform-provider-turso/internal/turso/tursotest"
)

// lifetime stands in for the *testing.T that tursotest.NewServer expects.
type lifetime struct{ cleanups []func() }

func (l *lifetime) Helper()          {}
func (l *lifetime) Cleanup(f func()) { l.cleanups = append(l.cleanups, f) }

func main() {
	l := &lifetime{}
	server := tursotest.NewServer(l)

	fmt.Printf("export TURSO_API_URL=%s\n", server.URL)
	fmt.Printf("export TURSO_API_TOKEN=%s\n", tursotest.Token)
	fmt.Printf("export TURSO_ORGANIZATION=%s\n", tursotest.Organization)
	fmt.Println("# a fake Turso API with one group, \"default\"; Ctrl-C to stop")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
	for _, f := range l.cleanups {
		f()
	}
}

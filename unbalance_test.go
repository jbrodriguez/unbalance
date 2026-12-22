package main

import (
	"os"
	"testing"

	"github.com/alecthomas/kong"
)

func TestAuthenticationIsOnByDefault(t *testing.T) {
	// The start script exports AUTH_ENABLED from unbalanced.cfg; without it
	// the daemon must still require a login.
	t.Setenv("AUTH_ENABLED", "")
	os.Unsetenv("AUTH_ENABLED")

	parser, err := kong.New(&cli)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.Parse(nil); err != nil {
		t.Fatal(err)
	}

	if !cli.AuthEnabled {
		t.Fatal("AUTH_ENABLED defaults to false")
	}
	if cli.SetupCodeFile != "/var/run/unbalanced/setup-code" {
		t.Fatalf("--setup-code-file defaults to %q", cli.SetupCodeFile)
	}
}

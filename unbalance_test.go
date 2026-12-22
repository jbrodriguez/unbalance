package main

import (
	"os"
	"strings"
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

func TestSettingsLogLeavesOutPasswordHash(t *testing.T) {
	saved := cli.AuthPassword
	t.Cleanup(func() { cli.AuthPassword = saved })

	const hash = "$argon2id$v=19$m=65536,t=1,p=4$c2FsdA$aGFzaA"
	cli.AuthPassword = hash
	logged := settingsForLog()
	if strings.Contains(logged, hash) || strings.Contains(logged, "c2FsdA") {
		t.Fatalf("settings log holds the password hash: %s", logged)
	}
	if !strings.Contains(logged, "AuthPassword:(set)") {
		t.Fatalf("settings log does not say the hash is set: %s", logged)
	}
	if cli.AuthPassword != hash {
		t.Fatal("formatting the log changed the settings")
	}

	cli.AuthPassword = ""
	if logged := settingsForLog(); !strings.Contains(logged, "AuthPassword:(empty)") {
		t.Fatalf("settings log does not say the hash is empty: %s", logged)
	}
}

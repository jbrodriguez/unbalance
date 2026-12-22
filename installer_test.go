package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const installerPath = "meta/template/unbalanced.plg"

// configCheckScript returns the installer's configuration check, the shell
// script it writes to /tmp/unbalanced-chkconf and runs, with its paths moved
// into dir.
func configCheckScript(t *testing.T, dir string) string {
	t.Helper()

	data, err := os.ReadFile(installerPath)
	if err != nil {
		t.Fatal(err)
	}
	plg := string(data)

	start := strings.Index(plg, `<FILE Name="/tmp/unbalanced-chkconf"`)
	if start < 0 {
		t.Fatal("installer has no configuration check")
	}
	body := plg[start:]
	body = body[strings.Index(body, "<![CDATA[")+len("<![CDATA[") : strings.Index(body, "]]>")]

	return strings.NewReplacer(
		"/boot/config/plugins/unbalanced/", dir+"/",
		"/tmp/unbalanced-chkconf", filepath.Join(dir, "unbalanced-chkconf"),
	).Replace(body)
}

// runConfigCheck runs the check over cfg and env the way the installer does,
// and returns the resulting unbalanced.cfg.
func runConfigCheck(t *testing.T, dir string) string {
	t.Helper()

	script := filepath.Join(dir, "unbalanced-chkconf")
	if err := os.WriteFile(script, []byte(configCheckScript(t, dir)), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command("/bin/bash", script).CombinedOutput()
	if err != nil {
		t.Fatalf("configuration check failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(script); !os.IsNotExist(err) {
		t.Fatal("configuration check did not remove itself")
	}

	cfg, err := os.ReadFile(filepath.Join(dir, "unbalanced.cfg"))
	if err != nil {
		t.Fatal(err)
	}

	return string(cfg)
}

// release20261107 is unbalanced.cfg as the 2026.11.07 installer wrote it.
const release20261107 = `SERVICE="enable"
PORT="7090"
RUNAS="nobody"
AUTH_ENABLED="false"
AUTH_USERNAME="admin"
`

const env20261107 = `DRY_RUN=true
NOTIFY_PLAN=0
NOTIFY_TRANSFER=0
RESERVED_AMOUNT=1
RESERVED_UNIT=Gb
RSYNC_ARGS=-X
VERBOSITY=0
REFRESH_RATE=1000
SPEED_WINDOW=90s
AUTH_PASSWORD_HASH=$argon2id$v=19$m=65536,t=1,p=4$c2FsdA$aGFzaA
`

func TestInstallerSwitchesAuthenticationOnOnce(t *testing.T) {
	cases := []struct {
		name string
		cfg  string
		want string
	}{
		{
			name: "disabled without marker is enabled and marked",
			cfg:  release20261107,
			want: strings.Replace(release20261107, `AUTH_ENABLED="false"`, `AUTH_ENABLED="true"`, 1) + "AUTH_MIGRATED=\"1\"\n",
		},
		{
			name: "disabled with marker stays disabled",
			cfg:  release20261107 + "AUTH_MIGRATED=\"1\"\n",
			want: release20261107 + "AUTH_MIGRATED=\"1\"\n",
		},
		{
			name: "enabled without marker stays enabled and is marked",
			cfg:  strings.Replace(release20261107, `AUTH_ENABLED="false"`, `AUTH_ENABLED="true"`, 1),
			want: strings.Replace(release20261107, `AUTH_ENABLED="false"`, `AUTH_ENABLED="true"`, 1) + "AUTH_MIGRATED=\"1\"\n",
		},
		{
			name: "release without authentication settings gets them on",
			cfg:  "SERVICE=\"enable\"\nPORT=\"7090\"\nRUNAS=\"nobody\"\n",
			want: "SERVICE=\"enable\"\nPORT=\"7090\"\nRUNAS=\"nobody\"\nAUTH_ENABLED=\"true\"\nAUTH_USERNAME=\"admin\"\nAUTH_MIGRATED=\"1\"\n",
		},
		{
			name: "missing final newline keeps the last setting intact",
			cfg:  strings.TrimSuffix(release20261107, "\n"),
			want: strings.Replace(release20261107, `AUTH_ENABLED="false"`, `AUTH_ENABLED="true"`, 1) + "AUTH_MIGRATED=\"1\"\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			cfgPath := filepath.Join(dir, "unbalanced.cfg")
			envPath := filepath.Join(dir, "unbalanced.env")
			if err := os.WriteFile(cfgPath, []byte(tc.cfg), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(envPath, []byte(env20261107), 0o600); err != nil {
				t.Fatal(err)
			}

			got := runConfigCheck(t, dir)
			if got != tc.want {
				t.Fatalf("first run:\n%s\nwant:\n%s", got, tc.want)
			}

			if again := runConfigCheck(t, dir); again != got {
				t.Fatalf("second run changed the file:\n%s\nafter first run:\n%s", again, got)
			}

			env, err := os.ReadFile(envPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(env) != env20261107 {
				t.Fatalf("configuration check changed unbalanced.env:\n%s", env)
			}

			leftovers, _ := filepath.Glob(filepath.Join(dir, "*.bak"))
			if len(leftovers) > 0 {
				t.Fatalf("configuration check left %v behind", leftovers)
			}
		})
	}
}

func TestInstallerChecksConfigurationBeforeRestart(t *testing.T) {
	data, err := os.ReadFile(installerPath)
	if err != nil {
		t.Fatal(err)
	}
	plg := string(data)

	check := strings.Index(plg, `<FILE Name="/tmp/unbalanced-chkconf"`)
	restart := strings.Index(plg, "scripts/start")
	if check < 0 || restart < 0 || check > restart {
		t.Fatal("the installer restarts the daemon before it checks the configuration, so an upgrade would run with the old settings")
	}
}

func TestInstallerDefaultsToAuthenticationOn(t *testing.T) {
	data, err := os.ReadFile(installerPath)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(data), `AUTH_ENABLED=\"false\"`) || strings.Contains(string(data), `AUTH_ENABLED="false"`) {
		t.Fatal(`installer still writes AUTH_ENABLED="false"`)
	}
}

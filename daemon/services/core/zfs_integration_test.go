package core

import (
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestZfsShareDatasetOnRealPool runs against real ZFS. It needs root and the
// zfs tools, and builds a small file-backed pool, so it only runs when asked:
//
//	UNBALANCE_ZFS_INTEGRATION=1 go test -run TestZfsShareDatasetOnRealPool ./daemon/services/core/
//
// Use a throwaway VM, never an Unraid server.
func TestZfsShareDatasetOnRealPool(t *testing.T) {
	if os.Getenv("UNBALANCE_ZFS_INTEGRATION") != "1" {
		t.Skip("set UNBALANCE_ZFS_INTEGRATION=1 to run against real zfs")
	}
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	if _, err := os.Stat("/etc/unraid-version"); err == nil {
		t.Skip("refusing to run on an Unraid server")
	}
	if p, err := exec.LookPath("zfs"); err == nil {
		old := zfsBin
		zfsBin = p
		t.Cleanup(func() { zfsBin = old })
	} else {
		t.Skip("zfs not installed")
	}

	run := func(name string, args ...string) string {
		t.Helper()
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %s %s", name, strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}

	tmp := t.TempDir()
	pool := fmt.Sprintf("unbalance-test-%d", os.Getpid())
	img := filepath.Join(tmp, "pool.img")
	src := filepath.Join(tmp, "disk1")
	dst := filepath.Join(tmp, "disk2")

	run("truncate", "-s", "256M", img)
	run("zpool", "create", "-O", "mountpoint="+dst, "-O", "compression=off", pool, img)
	t.Cleanup(func() { _ = exec.Command("zpool", "destroy", "-f", pool).Run() })

	if err := os.MkdirAll(filepath.Join(src, "movies", "Some Film"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 8<<20)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "movies", "Some Film", "film.mkv"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	dataset, err := ensureShareDataset(dst, "movies/Some Film")
	if err != nil {
		t.Fatalf("ensureShareDataset: %s", err)
	}
	if dataset != pool+"/movies" {
		t.Fatalf("dataset = %q, want %s/movies", dataset, pool)
	}

	// the transfer unbalanced runs: rsync -avPR <entry> <dst>/ from the source disk
	cmd := exec.Command("rsync", "-avPR", "movies/Some Film", dst+string(filepath.Separator))
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("rsync: %s %s", err, out)
	}

	if got := run("zfs", "list", "-H", "-o", "mounted,mountpoint", pool+"/movies"); got != "yes\t"+filepath.Join(dst, "movies") {
		t.Fatalf("%s/movies mounted,mountpoint = %q", pool, got)
	}
	if _, err := os.Stat(filepath.Join(dst, "movies", "Some Film", "film.mkv")); err != nil {
		t.Fatalf("the file did not land in the share: %s", err)
	}
	// the data must sit in the share dataset, not the pool's root dataset
	run("zpool", "sync", pool)
	refer, _ := strconv.ParseInt(run("zfs", "list", "-Hp", "-o", "refer", pool), 10, 64)
	used, _ := strconv.ParseInt(run("zfs", "list", "-Hp", "-o", "used", pool+"/movies"), 10, 64)
	if refer > 1<<20 || used < 4<<20 {
		t.Fatalf("root dataset refers %d bytes, share dataset uses %d: the data is not in the share dataset", refer, used)
	}

	// a second transfer into the same share creates nothing
	if again, err := ensureShareDataset(dst, "movies/Other Film"); err != nil || again != "" {
		t.Fatalf("second ensureShareDataset = %q, %v; want nothing to do", again, err)
	}
}

package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeZfs struct {
	calls    []string
	exists   map[string]bool // datasets "zfs list" finds
	failWith string          // "zfs create" fails with this output
	mount    func(dataset string)
}

func (f *fakeZfs) run(args ...string) (string, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	dataset := args[len(args)-1]
	switch args[0] {
	case "list":
		if f.exists[dataset] {
			return dataset, nil
		}
		return "cannot open '" + dataset + "': dataset does not exist", errors.New("exit status 1")
	case "create":
		if f.failWith != "" {
			return f.failWith, errors.New("exit status 1")
		}
		if f.mount != nil {
			f.mount(dataset)
		}
		return "", nil
	}
	return "", errors.New("unexpected zfs call")
}

// setupZfs makes a fake /mnt with disk2 mounted as fstype, and a fake zfs that
// mounts a created dataset at /mnt/<dataset>.
func setupZfs(t *testing.T, fstype string) (string, *fakeZfs) {
	t.Helper()

	mnt := t.TempDir()
	disk := filepath.Join(mnt, "disk2")
	if err := os.MkdirAll(disk, 0o755); err != nil {
		t.Fatal(err)
	}

	mounts := filepath.Join(t.TempDir(), "mounts")
	line := "disk2 " + disk + " " + fstype + " rw,xattr,posixacl 0 0\n"
	if err := os.WriteFile(mounts, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	fake := &fakeZfs{exists: map[string]bool{}}
	fake.mount = func(dataset string) { _ = os.MkdirAll(filepath.Join(mnt, dataset), 0o755) }

	oldMounts, oldRun := procMounts, runZfs
	procMounts, runZfs = mounts, fake.run
	t.Cleanup(func() { procMounts, runZfs = oldMounts, oldRun })

	return disk, fake
}

func TestEnsureShareDatasetCreatesMissingShare(t *testing.T) {
	disk, fake := setupZfs(t, "zfs")

	dataset, err := ensureShareDataset(disk, "movies/Some Film")
	if err != nil {
		t.Fatalf("ensureShareDataset returned error: %s", err)
	}
	if dataset != "disk2/movies" {
		t.Fatalf("dataset = %q, want disk2/movies", dataset)
	}
	if got := strings.Join(fake.calls, "; "); got != "list -H -o name disk2/movies; create disk2/movies" {
		t.Fatalf("zfs calls = %q", got)
	}
	if fi, err := os.Stat(filepath.Join(disk, "movies")); err != nil || !fi.IsDir() {
		t.Fatalf("share was not mounted at %s", filepath.Join(disk, "movies"))
	}
}

func TestEnsureShareDatasetLeavesExistingShare(t *testing.T) {
	disk, fake := setupZfs(t, "zfs")
	if err := os.MkdirAll(filepath.Join(disk, "movies"), 0o755); err != nil {
		t.Fatal(err)
	}

	dataset, err := ensureShareDataset(disk, "movies/Some Film")
	if err != nil || dataset != "" || len(fake.calls) != 0 {
		t.Fatalf("dataset = %q, err = %v, zfs calls = %v; want nothing done", dataset, err, fake.calls)
	}
}

func TestEnsureShareDatasetSkipsNonZfsDisk(t *testing.T) {
	disk, fake := setupZfs(t, "xfs")

	dataset, err := ensureShareDataset(disk, "movies/Some Film")
	if err != nil || dataset != "" || len(fake.calls) != 0 {
		t.Fatalf("dataset = %q, err = %v, zfs calls = %v; want nothing done", dataset, err, fake.calls)
	}
}

func TestEnsureShareDatasetSkipsEntryOutsideShare(t *testing.T) {
	disk, fake := setupZfs(t, "zfs")

	dataset, err := ensureShareDataset(disk, "file-at-disk-root.bin")
	if err != nil || dataset != "" || len(fake.calls) != 0 {
		t.Fatalf("dataset = %q, err = %v, zfs calls = %v; want nothing done", dataset, err, fake.calls)
	}
}

func TestEnsureShareDatasetRefusesUnmountedDataset(t *testing.T) {
	disk, fake := setupZfs(t, "zfs")
	fake.exists["disk2/movies"] = true

	_, err := ensureShareDataset(disk, "movies/Some Film")
	if err == nil || !strings.Contains(err.Error(), "exists but is not mounted") {
		t.Fatalf("err = %v, want an unmounted dataset error", err)
	}
	if strings.Contains(strings.Join(fake.calls, ";"), "create") {
		t.Fatalf("zfs create was called: %v", fake.calls)
	}
}

func TestEnsureShareDatasetReportsFailedCreate(t *testing.T) {
	disk, fake := setupZfs(t, "zfs")
	fake.failWith = "cannot create 'disk2/movies': permission denied"

	_, err := ensureShareDataset(disk, "movies/Some Film")
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("err = %v, want the zfs create output", err)
	}
	if _, statErr := os.Stat(filepath.Join(disk, "movies")); !os.IsNotExist(statErr) {
		t.Fatalf("a plain folder was left at %s", filepath.Join(disk, "movies"))
	}
}

func TestEnsureShareDatasetReportsCreatedButNotMounted(t *testing.T) {
	disk, fake := setupZfs(t, "zfs")
	fake.mount = nil

	_, err := ensureShareDataset(disk, "movies/Some Film")
	if err == nil || !strings.Contains(err.Error(), "not mounted") {
		t.Fatalf("err = %v, want a not-mounted error", err)
	}
}

func TestShareDatasetToCreateDoesNotRunZfs(t *testing.T) {
	disk, fake := setupZfs(t, "zfs")

	dataset, err := shareDatasetToCreate(disk, "movies/Some Film")
	if err != nil || dataset != "disk2/movies" || len(fake.calls) != 0 {
		t.Fatalf("dataset = %q, err = %v, zfs calls = %v", dataset, err, fake.calls)
	}
}

func TestZfsDatasetAtUnescapesSpaces(t *testing.T) {
	mounts := filepath.Join(t.TempDir(), "mounts")
	content := "tank/a\\040b /mnt/my\\040disk zfs rw 0 0\n"
	if err := os.WriteFile(mounts, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	old := procMounts
	procMounts = mounts
	t.Cleanup(func() { procMounts = old })

	dataset, err := zfsDatasetAt("/mnt/my disk")
	if err != nil || dataset != "tank/a b" {
		t.Fatalf("dataset = %q, err = %v", dataset, err)
	}
}

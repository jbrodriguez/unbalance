package core

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// On a ZFS array disk, Unraid mounts the pool's root dataset at /mnt/diskN and
// makes each share a child dataset (diskN/<share>). rsync -R would create a
// share missing on the destination as a plain folder inside the root dataset,
// so the share dataset is created first.

// package vars so tests can swap them
var (
	procMounts = "/proc/mounts"
	zfsBin     = "/usr/sbin/zfs"
	runZfs     = func(args ...string) (string, error) {
		out, err := exec.Command(zfsBin, args...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
)

// zfsDatasetAt returns the ZFS dataset mounted at path, or "" when path is not
// a ZFS mountpoint.
func zfsDatasetAt(path string) (string, error) {
	f, err := os.Open(procMounts)
	if err != nil {
		return "", err
	}
	defer f.Close()

	path = filepath.Clean(path)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		// /proc/mounts escapes spaces as \040, in the dataset name and the mountpoint
		mountpoint := strings.ReplaceAll(fields[1], `\040`, " ")
		if mountpoint == path {
			if fields[2] == "zfs" {
				return strings.ReplaceAll(fields[0], `\040`, " "), nil
			}
			return "", nil
		}
	}

	return "", scanner.Err()
}

// shareDatasetToCreate returns the dataset a transfer of entry onto dstRoot
// needs, or "" when the share is already there, entry is not inside a share,
// or dstRoot is not ZFS.
func shareDatasetToCreate(dstRoot, entry string) (string, error) {
	share, _, found := strings.Cut(filepath.ToSlash(entry), "/")
	if !found || share == "" {
		return "", nil
	}

	if _, err := os.Lstat(filepath.Join(dstRoot, share)); err == nil {
		return "", nil
	} else if !os.IsNotExist(err) {
		return "", err
	}

	pool, err := zfsDatasetAt(dstRoot)
	if err != nil || pool == "" {
		return "", err
	}

	return pool + "/" + share, nil
}

// ensureShareDataset creates the share dataset a transfer of entry onto
// dstRoot needs. It returns the dataset it created ("" if none was needed),
// and an error when the share can't be created as a mounted dataset: the
// transfer must not run then, or rsync would make a plain folder.
func ensureShareDataset(dstRoot, entry string) (string, error) {
	dataset, err := shareDatasetToCreate(dstRoot, entry)
	if err != nil || dataset == "" {
		return "", err
	}

	share := dataset[strings.LastIndex(dataset, "/")+1:]
	target := filepath.Join(dstRoot, share)

	if _, err := runZfs("list", "-H", "-o", "name", dataset); err == nil {
		return "", fmt.Errorf("zfs dataset %s exists but is not mounted at %s", dataset, target)
	}

	if out, err := runZfs("create", dataset); err != nil {
		return "", fmt.Errorf("unable to create zfs dataset %s: %s", dataset, strings.TrimSpace(out+" "+err.Error()))
	}

	if fi, err := os.Stat(target); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("created zfs dataset %s, but it is not mounted at %s", dataset, target)
	}

	return dataset, nil
}

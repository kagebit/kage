// Package scripts tests the shell scripts kage ships (THREAT_MODEL T-E5: install.sh
// refuses an archive whose SHA-256 does not match).
package scripts

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const goodKage = "#!/bin/sh\necho kagectl test\n"

var archName = map[string]string{"amd64": "amd64", "arm64": "arm64"}[runtime.GOARCH]

// release writes what goreleaser would: one archive for this machine and checksums.txt.
func release(t *testing.T, dir, version string, entry *tar.Header, body string) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(entry); err != nil {
		t.Fatal(err)
	}
	if entry.Typeflag == tar.TypeReg {
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("kagectl_%s_%s_%s.tar.gz", version, runtime.GOOS, archName)
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x  %s\n", sha256.Sum256(buf.Bytes()), name)
	f, err := os.OpenFile(filepath.Join(dir, "checksums.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(sum); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, name)
}

func regular() *tar.Header {
	return &tar.Header{Name: "kagectl", Mode: 0o755, Size: int64(len(goodKage)), Typeflag: tar.TypeReg}
}

func install(t *testing.T, env []string, args ...string) (string, string, error) {
	t.Helper()
	home := t.TempDir()
	cmd := exec.Command("sh", append([]string{"install.sh"}, args...)...)
	cmd.Env = append([]string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}, env...)
	out, err := cmd.CombinedOutput()
	return string(out), filepath.Join(home, ".local", "bin", "kagectl"), err
}

func skipUnlessUnix(t *testing.T) {
	if runtime.GOOS != "linux" || archName == "" {
		t.Skip("install.sh is tested on linux amd64/arm64")
	}
}

func TestInstallFromALocalSnapshot(t *testing.T) {
	skipUnlessUnix(t)
	dir := t.TempDir()
	release(t, dir, "1.2.3", regular(), goodKage)
	out, bin, err := install(t, nil, "--from-dir", dir)
	if err != nil || !strings.Contains(out, "Installed kagectl test") {
		t.Fatalf("%v\n%s", err, out)
	}
	if info, err := os.Lstat(bin); err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o755 {
		t.Fatalf("installed file: %v %v", info, err)
	}
}

func TestInstallRefusesACorruptArchive(t *testing.T) {
	skipUnlessUnix(t)
	dir := t.TempDir()
	archive := release(t, dir, "1.2.3", regular(), goodKage)
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 0xff // one byte flipped after the checksum was written
	if err := os.WriteFile(archive, data, 0o644); err != nil {
		t.Fatal(err)
	}
	out, bin, err := install(t, nil, "--from-dir", dir)
	if err == nil {
		t.Fatalf("a corrupt archive was installed:\n%s", out)
	}
	if _, statErr := os.Lstat(bin); statErr == nil {
		t.Fatal("nothing may be installed when the checksum fails")
	}
}

func TestInstallRefusesASymlinkInTheArchive(t *testing.T) {
	skipUnlessUnix(t)
	dir := t.TempDir()
	release(t, dir, "1.2.3", &tar.Header{Name: "kagectl", Linkname: "/bin/sh", Typeflag: tar.TypeSymlink, Mode: 0o777}, "")
	if out, _, err := install(t, nil, "--from-dir", dir); err == nil {
		t.Fatalf("a symlink was installed:\n%s", out)
	}
}

func TestInstallNeedsExactlyOneArchive(t *testing.T) {
	skipUnlessUnix(t)
	dir := t.TempDir()
	release(t, dir, "1.2.3", regular(), goodKage)
	release(t, dir, "1.2.4", regular(), goodKage)
	if out, _, err := install(t, nil, "--from-dir", dir); err == nil {
		t.Fatalf("two candidate archives must be refused:\n%s", out)
	}
}

func TestInstallValidatesTheVersionAndRefusesPlaceholders(t *testing.T) {
	skipUnlessUnix(t)
	for _, env := range [][]string{
		nil, // PLACEHOLDER defaults
		{"KAGE_VERSION=1.2.3"},
		{"KAGE_VERSION=1.2.3/../../x", "KAGE_BASE_URL=https://example.invalid/x"},
		{"KAGE_VERSION=1.2.3;id", "KAGE_BASE_URL=https://example.invalid/x"},
	} {
		if out, _, err := install(t, env); err == nil || strings.Contains(out, "curl") {
			t.Errorf("%v: must refuse before downloading, got %v\n%s", env, err, out)
		}
	}
}

func TestInstallHelpWorksFromAPipe(t *testing.T) {
	skipUnlessUnix(t)
	script, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-s", "--", "-h")
	cmd.Stdin = bytes.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--system") {
		t.Fatalf("%v\n%s", err, out)
	}
}

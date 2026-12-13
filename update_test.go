package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func tgz(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUpgradeAvailable(t *testing.T) {
	cases := []struct {
		current, latest string
		want            bool
	}{
		{"v0.1.0", "v0.2.0", true},
		{"v0.9.9", "v0.10.0", true},
		{"v0.2.0", "v0.2.0", false},
		{"v0.10.0", "v0.9.9", false},
		{"dev", "v0.2.0", true},
		{"v0.0.0-20261213005938-317d048f85b8", "v0.2.0", true},
		{"v0.2.0", "not-a-tag", false},
	}
	for _, c := range cases {
		if got := upgradeAvailable(c.current, c.latest); got != c.want {
			t.Errorf("upgradeAvailable(%q, %q) = %v, want %v", c.current, c.latest, got, c.want)
		}
	}
}

func TestReleaseAssetNameMatchesTheWorkflowAndTheInstaller(t *testing.T) {
	if got := releaseAsset("v0.2.0", "linux", "arm64"); got != "peabody_v0.2.0_linux_arm64.tar.gz" {
		t.Fatalf("asset = %q", got)
	}
}

func TestLatestTagFollowsTheReleaseRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/releases/latest" {
			t.Errorf("path = %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/lucasvidela94/peabody/releases/tag/v0.2.0", http.StatusFound)
	}))
	defer srv.Close()

	tag, err := latestTag(context.Background(), srv.Client(), srv.URL)
	if err != nil || tag != "v0.2.0" {
		t.Fatalf("tag = %q, err = %v", tag, err)
	}
}

func TestLatestTagRefusesAReleasePageWithoutATag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/lucasvidela94/peabody/releases", http.StatusFound)
	}))
	defer srv.Close()

	if tag, err := latestTag(context.Background(), srv.Client(), srv.URL); err == nil {
		t.Fatalf("want an error, got tag %q", tag)
	}
}

func releaseServer(t *testing.T, tag, asset string, tarball []byte, hash string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/download/" + tag + "/checksums.txt":
			_, _ = w.Write([]byte(hash + "  " + asset + "\n"))
		case "/releases/download/" + tag + "/" + asset:
			_, _ = w.Write(tarball)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestDownloadBinaryVerifiesTheChecksum(t *testing.T) {
	bin := []byte("#!/bin/sh\necho peabody\n")
	tarball := tgz(t, "peabody", bin)
	asset := releaseAsset("v0.2.0", "linux", "amd64")
	sum := sha256.Sum256(tarball)
	srv := releaseServer(t, "v0.2.0", asset, tarball, hex.EncodeToString(sum[:]))
	defer srv.Close()

	got, err := downloadBinary(context.Background(), srv.Client(), srv.URL, "v0.2.0", "linux", "amd64")
	if err != nil || !bytes.Equal(got, bin) {
		t.Fatalf("binary = %q, err = %v", got, err)
	}
}

func TestDownloadBinaryRefusesAMismatchedChecksum(t *testing.T) {
	tarball := tgz(t, "peabody", []byte("binary"))
	asset := releaseAsset("v0.2.0", "linux", "amd64")
	srv := releaseServer(t, "v0.2.0", asset, tarball, "deadbeef")
	defer srv.Close()

	if _, err := downloadBinary(context.Background(), srv.Client(), srv.URL, "v0.2.0", "linux", "amd64"); err == nil {
		t.Fatal("want a checksum error")
	}
}

func TestInstallBinaryReplacesTheExecutable(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "peabody")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installBinary([]byte("new"), exe); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(exe)
	if err != nil || string(got) != "new" {
		t.Fatalf("content = %q, err = %v", got, err)
	}
	info, err := os.Stat(exe)
	if err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("not executable: %v %v", info, err)
	}
}

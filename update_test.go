package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
	installer, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(installer), `asset="${bin}_${version}_${os}_${arch}.tar.gz"`) {
		t.Fatal("install.sh no longer builds the asset name releaseAsset uses")
	}
	workflow, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(workflow), `peabody_${tag}_${os}_${arch}.tar.gz`) {
		t.Fatal("release.yml no longer builds the asset name releaseAsset uses")
	}
}

func TestUpdateMode(t *testing.T) {
	a := &app{config: filepath.Join(t.TempDir(), "config.json")}
	if got := a.updateMode(); got != "auto" {
		t.Fatalf("default = %q", got)
	}
	if err := os.WriteFile(a.config, []byte(`{"update":"notify"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := a.updateMode(); got != "notify" {
		t.Fatalf("config = %q", got)
	}
	t.Setenv("PEABODY_UPDATE", "OFF")
	if got := a.updateMode(); got != "off" {
		t.Fatalf("env = %q", got)
	}
}

func TestShouldCheckForUpdates(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"map"}, true},
		{[]string{"record", "topic", "sub", "pass"}, true},
		{[]string{"due"}, false},
		{[]string{"due", "--count"}, false},
		{[]string{"update"}, false},
		{[]string{"version"}, false},
		{[]string{"setup", "--write"}, false},
	}
	for _, c := range cases {
		if got := shouldCheckForUpdates(c.args); got != c.want {
			t.Errorf("shouldCheckForUpdates(%v) = %v, want %v", c.args, got, c.want)
		}
	}
}

func TestMaybeAutoUpdateOffWritesNoStamp(t *testing.T) {
	a := &app{data: filepath.Join(t.TempDir(), "data", "peabody.db"), config: filepath.Join(t.TempDir(), "config.json")}
	t.Setenv("PEABODY_UPDATE", "off")
	a.maybeAutoUpdate()
	if _, err := os.Stat(filepath.Join(filepath.Dir(a.data), "update-check")); !os.IsNotExist(err) {
		t.Fatalf("stamp written with updates off: %v", err)
	}
}

func TestRefreshSkillWithoutAnInstalledSkillIsANoOp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a := &app{}
	if err := a.refreshSkill(context.Background(), "/nonexistent", false); err != nil {
		t.Fatalf("want nil without an installed skill, got %v", err)
	}
}

func TestRefreshSkillReportsAFailingSetup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".claude", "skills", "peabody"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "skills", "peabody", "SKILL.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "peabody")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexit 7\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := &app{}
	if err := a.refreshSkill(context.Background(), exe, false); err == nil {
		t.Fatal("want an error when the new binary cannot refresh the skill")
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

func latestServer(t *testing.T, tag string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/releases/latest" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/lucasvidela94/peabody/releases/tag/"+tag, http.StatusFound)
	}))
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = old }()
	fn()
	_ = w.Close()
	msg, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(msg)
}

func TestCmdUpdateReportsUpToDate(t *testing.T) {
	srv := latestServer(t, "v0.2.0")
	defer srv.Close()
	saved := version
	version = "v0.2.0"
	defer func() { version = saved }()

	out := &bytes.Buffer{}
	a := &app{out: out, releaseBase: srv.URL}
	if err := a.cmdUpdate(nil); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "peabody v0.2.0 is up to date\n" {
		t.Fatalf("out = %q", got)
	}
}

func TestCmdUpdateCheckShowsTheNewerTag(t *testing.T) {
	srv := latestServer(t, "v0.3.0")
	defer srv.Close()
	saved := version
	version = "v0.2.0"
	defer func() { version = saved }()

	out := &bytes.Buffer{}
	a := &app{out: out, releaseBase: srv.URL}
	if err := a.cmdUpdate([]string{"--check"}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "peabody v0.3.0 is available\n" {
		t.Fatalf("out = %q", got)
	}
}

func TestMaybeAutoUpdateNotifies(t *testing.T) {
	srv := latestServer(t, "v0.3.0")
	defer srv.Close()
	saved := version
	version = "v0.2.0"
	defer func() { version = saved }()

	dir := t.TempDir()
	a := &app{data: filepath.Join(dir, "data", "peabody.db"), config: filepath.Join(dir, "config.json"), releaseBase: srv.URL}
	t.Setenv("PEABODY_UPDATE", "notify")
	msg := captureStderr(t, a.maybeAutoUpdate)
	if !strings.Contains(msg, "v0.3.0 is available") {
		t.Fatalf("stderr = %q", msg)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "update-check")); err != nil {
		t.Fatalf("stamp: %v", err)
	}
}

func TestMaybeAutoUpdateSkipsAFreshStamp(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.NotFound(w, r)
	}))
	defer srv.Close()
	saved := version
	version = "v0.2.0"
	defer func() { version = saved }()

	dir := t.TempDir()
	data := filepath.Join(dir, "data", "peabody.db")
	a := &app{data: data, config: filepath.Join(dir, "config.json"), releaseBase: srv.URL}
	t.Setenv("PEABODY_UPDATE", "auto")
	if err := os.MkdirAll(filepath.Dir(data), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(data), "update-check"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a.maybeAutoUpdate()
	if hits != 0 {
		t.Fatalf("checked the network with a fresh stamp (%d hits)", hits)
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

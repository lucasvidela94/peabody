package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

const (
	releaseRepo          = "lucasvidela94/peabody"
	releaseBase          = "https://github.com/" + releaseRepo
	updateInterval       = 24 * time.Hour
	checkTimeout         = 3 * time.Second
	explicitCheckTimeout = 10 * time.Second
	downloadTimeout      = 30 * time.Second
	maxDownload          = 64 << 20
)

func resolveVersion(linked string, info *debug.BuildInfo) string {
	if linked != "dev" {
		return linked
	}
	if info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return linked
	}
	return info.Main.Version
}

func currentVersion() string {
	info, _ := debug.ReadBuildInfo()
	return resolveVersion(version, info)
}

func parseRelease(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func isReleaseVersion(v string) bool {
	_, ok := parseRelease(v)
	return ok
}

func upgradeAvailable(current, latest string) bool {
	last, ok := parseRelease(latest)
	if !ok {
		return false
	}
	cur, ok := parseRelease(current)
	if !ok {
		return true
	}
	for i := range last {
		if cur[i] != last[i] {
			return cur[i] < last[i]
		}
	}
	return false
}

func releaseAsset(tag, goos, goarch string) string {
	return fmt.Sprintf("peabody_%s_%s_%s.tar.gz", tag, goos, goarch)
}

func tagFromReleaseURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[len(parts)-2] != "tag" {
		return "", false
	}
	tag := parts[len(parts)-1]
	if !isReleaseVersion(tag) {
		return "", false
	}
	return tag, true
}

func latestTag(ctx context.Context, client *http.Client, base string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/releases/latest", http.NoBody)
	if err != nil {
		return "", err
	}
	still := *client
	still.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := still.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return "", fmt.Errorf("%s: no latest release (HTTP %d)", base, resp.StatusCode)
	}
	tag, ok := tagFromReleaseURL(resp.Header.Get("Location"))
	if !ok {
		return "", fmt.Errorf("%s: latest release has no version tag", base)
	}
	return tag, nil
}

func fetch(ctx context.Context, client *http.Client, address string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", address, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%s: response larger than %d bytes", address, limit)
	}
	return body, nil
}

func checkSumFor(sums, asset string) string {
	for _, line := range strings.Split(sums, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == asset {
			return fields[0]
		}
	}
	return ""
}

func extractBinary(tarball []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(tarball))
	if err != nil {
		return nil, err
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag != tar.TypeReg || filepath.Base(hdr.Name) != "peabody" {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxDownload+1))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > maxDownload {
			return nil, errors.New("release binary is too large")
		}
		return data, nil
	}
	return nil, errors.New("release has no peabody binary")
}

func downloadBinary(ctx context.Context, client *http.Client, base, tag, goos, goarch string) ([]byte, error) {
	asset := releaseAsset(tag, goos, goarch)
	root := base + "/releases/download/" + tag + "/"
	sums, err := fetch(ctx, client, root+"checksums.txt", 1<<20)
	if err != nil {
		return nil, err
	}
	want := checkSumFor(string(sums), asset)
	if want == "" {
		return nil, fmt.Errorf("%s: %s is not in checksums.txt", tag, asset)
	}
	tarball, err := fetch(ctx, client, root+asset, maxDownload)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(tarball)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), want) {
		return nil, fmt.Errorf("%s: checksum mismatch", asset)
	}
	return extractBinary(tarball)
}

func installBinary(data []byte, exe string) error {
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".peabody-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o755); err != nil {
		return err
	}
	return os.Rename(name, exe)
}

func currentExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

func anySkillInstalled() bool {
	for _, t := range skillTargets() {
		if _, err := os.Stat(t.path); err == nil {
			return true
		}
	}
	return false
}

func (a *app) refreshSkill(ctx context.Context, exe string, show bool) error {
	if !anySkillInstalled() {
		return nil
	}
	cmd := exec.CommandContext(ctx, exe, "setup", "--write")
	if show {
		cmd.Stdout, cmd.Stderr = a.out, os.Stderr
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("skill refresh: %w", err)
	}
	return nil
}

func (a *app) releaseRoot() string {
	if a.releaseBase != "" {
		return a.releaseBase
	}
	return releaseBase
}

func (a *app) installRelease(ctx context.Context, tag string, showSkill bool) error {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return fmt.Errorf("self-update supports linux and macOS, not %s", runtime.GOOS)
	}
	exe, err := currentExecutable()
	if err != nil {
		return err
	}
	data, err := downloadBinary(ctx, &http.Client{Timeout: downloadTimeout}, a.releaseRoot(), tag, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	if err := installBinary(data, exe); err != nil {
		return fmt.Errorf("replace %s: %w", exe, err)
	}
	if err := a.refreshSkill(context.WithoutCancel(ctx), exe, showSkill); err != nil {
		return fmt.Errorf("binary updated to %s, but %w", tag, err)
	}
	return nil
}

func (a *app) cmdUpdate(args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	check := fs.Bool("check", false, "report the latest release without installing it")
	if _, err := parseWithPositionals(fs, args, 0); err != nil {
		return err
	}
	current := currentVersion()
	latest, err := latestTag(context.Background(), &http.Client{Timeout: explicitCheckTimeout}, a.releaseRoot())
	if err != nil {
		return err
	}
	if !upgradeAvailable(current, latest) {
		return a.write("peabody " + current + " is up to date\n")
	}
	if *check {
		return a.write("peabody " + latest + " is available\n")
	}
	ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
	defer cancel()
	if err := a.installRelease(ctx, latest, true); err != nil {
		return err
	}
	return a.write("updated to peabody " + latest + "\n")
}

func (a *app) updateMode() string {
	mode := os.Getenv("PEABODY_UPDATE")
	if mode == "" {
		if c, err := a.readConfig(); err == nil {
			mode = c.Update
		}
	}
	if mode == "" {
		mode = "auto"
	}
	return strings.ToLower(mode)
}

func (a *app) maybeAutoUpdate() {
	mode := a.updateMode()
	if mode == "off" {
		return
	}
	current := currentVersion()
	if !isReleaseVersion(current) {
		return
	}
	stamp := filepath.Join(filepath.Dir(a.data), "update-check")
	if info, err := os.Stat(stamp); err == nil && time.Since(info.ModTime()) < updateInterval {
		return
	}
	if err := os.MkdirAll(filepath.Dir(stamp), 0o750); err != nil {
		return
	}
	if err := os.WriteFile(stamp, nil, 0o600); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	latest, err := latestTag(ctx, &http.Client{Timeout: checkTimeout}, a.releaseRoot())
	cancel()
	if err != nil || !upgradeAvailable(current, latest) {
		return
	}
	if mode != "auto" {
		fmt.Fprintf(os.Stderr, "peabody: %s is available (run `peabody update`)\n", latest)
		return
	}
	ctx, cancel = context.WithTimeout(context.Background(), downloadTimeout)
	err = a.installRelease(ctx, latest, false)
	cancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "peabody: %v\n", err)
		return
	}
	fmt.Fprintf(os.Stderr, "peabody: updated to %s\n", latest)
}

func shouldCheckForUpdates(args []string) bool {
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "update", "version", "-v", "--version", "help", "-h", "--help", "setup", "due":
		return false
	}
	return true
}

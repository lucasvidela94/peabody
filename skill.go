package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed SKILL.md
var skillMarkdown []byte

//go:embed plugins/peabody.js
var pluginSource []byte

type skillTarget struct {
	agent  string
	path   string
	plugin string
}

func skillTargets() []skillTarget {
	home, _ := os.UserHomeDir()
	candidates := []struct{ agent, root, skills string }{
		{"claude", filepath.Join(home, ".claude"), "skills"},
		{"opencode", filepath.Join(home, ".config", "opencode"), "skills"},
		{"agents", filepath.Join(home, ".agents"), "skills"},
	}
	var out []skillTarget
	for _, c := range candidates {
		if _, err := os.Stat(c.root); err != nil {
			continue
		}
		t := skillTarget{c.agent, filepath.Join(c.root, c.skills, "peabody", "SKILL.md"), ""}
		if c.agent == "opencode" {
			t.plugin = filepath.Join(c.root, "plugins", "peabody.js")
		}
		out = append(out, t)
	}
	return out
}

func (a *app) cmdSetup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	write := fs.Bool("write", false, "install the skill (without it, setup only shows the plan)")
	if _, err := parseWithPositionals(fs, args, 0); err != nil {
		return err
	}
	targets := skillTargets()
	if len(targets) == 0 {
		return fmt.Errorf("no agent found: looked for ~/.claude, ~/.config/opencode and ~/.agents")
	}
	var b strings.Builder
	for _, t := range targets {
		if !*write {
			fmt.Fprintf(&b, "would install  %-8s  %s\n", t.agent, t.path)
			if t.plugin != "" {
				fmt.Fprintf(&b, "would install  %-8s  %s\n", t.agent, t.plugin)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(t.path), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(t.path, skillMarkdown, 0o600); err != nil {
			return err
		}
		fmt.Fprintf(&b, "installed  %-8s  %s\n", t.agent, t.path)
		if t.plugin == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(t.plugin), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(t.plugin, pluginSource, 0o600); err != nil {
			return err
		}
		fmt.Fprintf(&b, "installed  %-8s  %s\n", t.agent, t.plugin)
	}
	if !*write {
		b.WriteString("\nrun `peabody setup --write` to install\n")
	}
	return a.write(b.String())
}

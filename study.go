package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/lucasvidela94/peabody/internal/course"
)

type config struct {
	Harness string `json:"harness"`
	Update  string `json:"update"`
}

var harnesses = []string{"claude", "opencode"}

func harnessArgv(bin, harness, prompt string) []string {
	if harness == "opencode" {
		return []string{bin, "--prompt", prompt}
	}
	return []string{bin, prompt}
}

func (a *app) readConfig() (config, error) {
	var c config
	data, err := os.ReadFile(a.config)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("%s: %w", a.config, err)
	}
	return c, nil
}

func (a *app) chooseHarness(with string) (name, bin string, err error) {
	if with == "" {
		c, err := a.readConfig()
		if err != nil {
			return "", "", err
		}
		with = c.Harness
	}
	supported := strings.Join(harnesses, ", ")
	if with != "" {
		if !slices.Contains(harnesses, with) {
			return "", "", fmt.Errorf("unknown agent %q (supported: %s)", with, supported)
		}
		bin, err := a.lookPath(with)
		if err != nil {
			return "", "", fmt.Errorf("%s is not on PATH", with)
		}
		return with, bin, nil
	}
	for _, h := range harnesses {
		if bin, err := a.lookPath(h); err == nil {
			return h, bin, nil
		}
	}
	return "", "", fmt.Errorf("no supported agent on PATH: install one of %s", supported)
}

func (a *app) cmdStudy(args []string) error {
	fs := flag.NewFlagSet("study", flag.ContinueOnError)
	with := fs.String("with", "", "agent to open: "+strings.Join(harnesses, " or ")+" (default: config, then the first installed)")
	printOnly := fs.Bool("print", false, "show the command instead of running it")
	if _, err := parseWithPositionals(fs, args, 0); err != nil {
		return err
	}
	name, bin, err := a.chooseHarness(*with)
	if err != nil {
		return err
	}
	topics, err := a.topics()
	if err != nil {
		return err
	}
	argv := harnessArgv(bin, name, course.StudyPrompt(topics, a.now()))
	if *printOnly {
		return a.write(shellJoin(argv) + "\n")
	}
	return a.launch(argv)
}

func launchInteractive(argv []string) error {
	cmd := exec.CommandContext(context.Background(), argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func shellJoin(argv []string) string {
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		if arg != "" && strings.IndexFunc(arg, func(r rune) bool {
			return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./=:", r)
		}) < 0 {
			quoted[i] = arg
			continue
		}
		quoted[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

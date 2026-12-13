package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/lucasvidela94/peabody/internal/course"
	"github.com/lucasvidela94/peabody/internal/store"
)

var version = "dev"

const usage = `peabody: a Socratic tutor's ledger. Your agent teaches; peabody keeps the evidence
and schedules the reviews.

Daily:
  peabody                     what is due today, and what to run next
  peabody study [--with X]    open your agent (claude, opencode) on today's reviews
  peabody map [topic]         progress per topic, or per subskill of one topic
  peabody stats [--json]      cold-check and review pass rates over time
  peabody nudge               one line if a review is due, nothing otherwise (for hooks)

Used by the agent (add --json to map and due):
  peabody start <topic> --subskills "a,b,c" [--project P]
  peabody record <topic> <subskill> pass|fail --level N [--recall] --quote "..."
  peabody note <topic> <subskill> "misconception"
  peabody due [--count] [--json]

Setup:
  peabody setup [--write]     install the skill into the agents found in $HOME
  peabody update [--check]    replace the binary with the latest release
  peabody version

Start a topic by asking your agent: "teach me <topic>".
`

type app struct {
	out         io.Writer
	data        string
	config      string
	now         func() time.Time
	lookPath    func(string) (string, error)
	launch      func(argv []string) error
	releaseBase string
}

func main() {
	a := &app{
		out:      os.Stdout,
		data:     dataPath(),
		config:   configPath(),
		now:      time.Now,
		lookPath: exec.LookPath,
		launch:   launchInteractive,
	}
	err := a.run(os.Args[1:])
	if err == nil {
		if shouldCheckForUpdates(os.Args[1:]) {
			a.maybeAutoUpdate()
		}
		return
	}
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	fmt.Fprintln(os.Stderr, "peabody: "+err.Error())
	os.Exit(1)
}

func dataPath() string {
	if p := os.Getenv("PEABODY_DATA"); p != "" {
		return p
	}
	dir := os.Getenv("XDG_DATA_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dir, "peabody", "peabody.db")
}

func configPath() string {
	if p := os.Getenv("PEABODY_CONFIG"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "peabody", "config.json")
}

func (a *app) run(args []string) error {
	if len(args) == 0 {
		return a.cmdHome()
	}
	switch args[0] {
	case "version", "-v", "--version":
		return a.write("peabody " + currentVersion() + "\n")
	case "start":
		return a.cmdStart(args[1:])
	case "map":
		return a.cmdMap(args[1:])
	case "record":
		return a.cmdRecord(args[1:])
	case "note":
		return a.cmdNote(args[1:])
	case "due":
		return a.cmdDue(args[1:])
	case "stats":
		return a.cmdStats(args[1:])
	case "nudge":
		return a.cmdNudge(args[1:])
	case "study":
		return a.cmdStudy(args[1:])
	case "setup":
		return a.cmdSetup(args[1:])
	case "update":
		return a.cmdUpdate(args[1:])
	case "help", "-h", "--help":
		return a.write(usage)
	}
	return fmt.Errorf("unknown command %q (run `peabody help`)", args[0])
}

func (a *app) open() (*store.Store, error) {
	return store.Open(a.data)
}

func (a *app) topics() ([]store.Topic, error) {
	s, err := a.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = s.Close() }()
	return s.Topics(context.Background())
}

func (a *app) cmdHome() error {
	topics, err := a.topics()
	if err != nil {
		return err
	}
	_, err = io.WriteString(a.out, course.RenderHome(topics, a.now()))
	return err
}

func (a *app) cmdDue(args []string) error {
	fs := flag.NewFlagSet("due", flag.ContinueOnError)
	count := fs.Bool("count", false, "print only the number of reviews due")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if _, err := parseWithPositionals(fs, args, 0); err != nil {
		return err
	}
	topics, err := a.topics()
	if err != nil {
		return err
	}
	due := course.Due(topics, a.now())
	if *count {
		_, err = fmt.Fprintln(a.out, len(due))
		return err
	}
	if *asJSON {
		return a.writeJSON(due)
	}
	_, err = io.WriteString(a.out, course.RenderDue(due))
	return err
}

func (a *app) cmdStart(args []string) error {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	subskills := fs.String("subskills", "", "comma-separated subskills, in teaching order")
	project := fs.String("project", "", "optional project tag")
	topic, err := parseWithPositionals(fs, args, 1)
	if err != nil {
		return err
	}
	names := splitList(*subskills)
	if len(names) == 0 {
		return errors.New("start needs --subskills, e.g. --subskills \"goroutines,channels,select\"")
	}
	s, err := a.open()
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	return s.CreateTopic(context.Background(), topic[0], *project, names, a.now())
}

func (a *app) cmdMap(args []string) error {
	fs := flag.NewFlagSet("map", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "machine-readable output")
	pos, err := parseWithPositionals(fs, args, -1)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return fmt.Errorf("map takes one topic, got %d (quote names with spaces)", len(pos))
	}
	topics, err := a.topics()
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		views := make([]course.TopicView, 0, len(topics))
		for _, t := range topics {
			views = append(views, course.Summarize(t, a.now()))
		}
		if *asJSON {
			return a.writeJSON(views)
		}
		return a.write(course.RenderTopics(views))
	}
	for _, t := range topics {
		if t.Name == pos[0] {
			v := course.Summarize(t, a.now())
			if *asJSON {
				return a.writeJSON(v)
			}
			return a.write(course.RenderMap(v))
		}
	}
	return fmt.Errorf("%w: %s (run `peabody map` to list topics)", store.ErrTopicNotFound, pos[0])
}

func (a *app) write(s string) error {
	_, err := io.WriteString(a.out, s)
	return err
}

func (a *app) writeJSON(v any) error {
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func (a *app) cmdRecord(args []string) error {
	fs := flag.NewFlagSet("record", flag.ContinueOnError)
	level := fs.Int("level", -1, "the level this check tested, 0-5")
	recall := fs.Bool("recall", false, "the learner answered from memory, without help in this exchange")
	quote := fs.String("quote", "", "the learner's own words, verbatim")
	pos, err := parseWithPositionals(fs, args, 3)
	if err != nil {
		return err
	}
	if pos[2] != "pass" && pos[2] != "fail" {
		return fmt.Errorf("outcome must be pass or fail, got %q", pos[2])
	}
	if *level < 0 {
		return errors.New("record needs --level: the level this check tested, 0-5")
	}
	s, err := a.open()
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	e := course.Evidence{Level: *level, Passed: pos[2] == "pass", Recall: *recall, Quote: *quote}
	view, err := course.Record(context.Background(), s, pos[0], pos[1], e, a.now())
	if err != nil {
		return err
	}
	return a.write(course.RenderMap(view))
}

func (a *app) cmdNudge(args []string) error {
	fs := flag.NewFlagSet("nudge", flag.ContinueOnError)
	if _, err := parseWithPositionals(fs, args, 0); err != nil {
		return err
	}
	topics, err := a.topics()
	if err != nil {
		return err
	}
	return a.write(course.Nudge(topics, a.now()))
}

func (a *app) cmdStats(args []string) error {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "machine-readable output")
	if _, err := parseWithPositionals(fs, args, 0); err != nil {
		return err
	}
	topics, err := a.topics()
	if err != nil {
		return err
	}
	v := course.Stats(topics, a.now())
	if *asJSON {
		return a.writeJSON(v)
	}
	return a.write(course.RenderStats(v))
}

func (a *app) cmdNote(args []string) error {
	fs := flag.NewFlagSet("note", flag.ContinueOnError)
	pos, err := parseWithPositionals(fs, args, 3)
	if err != nil {
		return err
	}
	s, err := a.open()
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	return course.Note(context.Background(), s, pos[0], pos[1], pos[2], a.now())
}

func parseWithPositionals(fs *flag.FlagSet, args []string, want int) ([]string, error) {
	var positionals []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		positionals = append(positionals, args[0])
		args = args[1:]
	}
	if want >= 0 && len(positionals) != want {
		return nil, fmt.Errorf("%s takes %d argument(s), got %d", fs.Name(), want, len(positionals))
	}
	return positionals, nil
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

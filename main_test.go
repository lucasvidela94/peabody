package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	app       *app
	out       *bytes.Buffer
	clock     time.Time
	installed []string
	launched  []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{out: &bytes.Buffer{}, clock: time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)}
	f.app = &app{
		out:    f.out,
		data:   filepath.Join(dir, "peabody.db"),
		config: filepath.Join(dir, "config.json"),
		now:    func() time.Time { return f.clock },
		lookPath: func(name string) (string, error) {
			for _, n := range f.installed {
				if n == name {
					return "/usr/bin/" + name, nil
				}
			}
			return "", errors.New("not found")
		},
		launch: func(argv []string) error {
			f.launched = argv
			return nil
		},
	}
	return f
}

func (f *fixture) run(t *testing.T, args ...string) string {
	t.Helper()
	f.out.Reset()
	if err := f.app.run(args); err != nil {
		t.Fatalf("peabody %v: %v", args, err)
	}
	return f.out.String()
}

func (f *fixture) runErr(t *testing.T, args ...string) error {
	t.Helper()
	f.out.Reset()
	err := f.app.run(args)
	if err == nil {
		t.Fatalf("peabody %v: want an error, got output %q", args, f.out.String())
	}
	return err
}

func TestVersionComesFromTheModuleWhenNoLinkerFlagWasSet(t *testing.T) {
	if got := resolveVersion("dev", &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}}); got != "v0.1.0" {
		t.Fatalf("go install version = %q", got)
	}
	if got := resolveVersion("dev", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}); got != "dev" {
		t.Fatalf("a local build must keep dev, got %q", got)
	}
	if got := resolveVersion("v1.2.3", &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}}); got != "v1.2.3" {
		t.Fatalf("an injected version must win, got %q", got)
	}
}

func TestStartThenMapShowsEverySubskillUnaware(t *testing.T) {
	f := newFixture(t)
	f.run(t, "start", "go concurrency", "--subskills", "goroutines, channels,select")

	want := "" +
		"go concurrency  ··········  0%\n" +
		"  goroutines    ··········  0/5  not started\n" +
		"  channels      ··········  0/5  not started\n" +
		"  select        ··········  0/5  not started\n"
	if got := f.run(t, "map", "go concurrency"); got != want {
		t.Fatalf("map:\n%s\nwant:\n%s", got, want)
	}
}

func started(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.run(t, "start", "go concurrency", "--subskills", "goroutines,channels,select")
	return f
}

func TestRecordRefusesEvidenceWithoutAQuote(t *testing.T) {
	f := started(t)
	err := f.runErr(t, "record", "go concurrency", "channels", "pass", "--level", "3")
	if !strings.Contains(err.Error(), "--quote") {
		t.Fatalf("error must name --quote, got: %v", err)
	}
}

func TestRecordNamesTheSubskillsWhenOneIsUnknown(t *testing.T) {
	f := started(t)
	err := f.runErr(t, "record", "go concurrency", "mutexes", "pass", "--level", "3", "--quote", "x")
	if !strings.Contains(err.Error(), "goroutines, channels, select") {
		t.Fatalf("error must list the topic's subskills, got: %v", err)
	}
}

func TestRecordRefusesAnOutcomeThatIsNotPassOrFail(t *testing.T) {
	f := started(t)
	err := f.runErr(t, "record", "go concurrency", "channels", "ok", "--level", "3", "--quote", "x")
	if !strings.Contains(err.Error(), "pass or fail") {
		t.Fatalf("error must say pass or fail, got: %v", err)
	}
}

func TestPromptedPassesLeaveTheSubskillLearning(t *testing.T) {
	f := started(t)
	f.run(t, "record", "go concurrency", "channels", "pass", "--level", "2", "--quote", "a send blocks until someone receives")

	got := f.run(t, "map", "go concurrency")
	if !strings.Contains(got, "  channels      ··········  0/5  learning\n") {
		t.Fatalf("map:\n%s", got)
	}
}

func TestARecalledLevelIsEarnedAndScheduled(t *testing.T) {
	f := started(t)
	f.run(t, "record", "go concurrency", "channels", "pass", "--level", "3", "--quote", "unbuffered send blocks")
	f.run(t, "record", "go concurrency", "channels", "pass", "--level", "3", "--recall", "--quote", "range stops when the channel is closed")

	got := f.run(t, "map", "go concurrency")
	if !strings.Contains(got, "go concurrency  ██········  20%\n") {
		t.Fatalf("overall must be 3 of 15 levels:\n%s", got)
	}
	if !strings.Contains(got, "  channels      ██████····  3/5  review in 2d\n") {
		t.Fatalf("map:\n%s", got)
	}
}

func TestAFailedRecallDoesNotScheduleWhatWasNeverLearned(t *testing.T) {
	f := started(t)
	f.run(t, "record", "go concurrency", "channels", "fail", "--level", "0", "--recall", "--quote", "no idea what a channel is")

	f.clock = f.clock.AddDate(0, 0, 2)
	if got := strings.TrimSpace(f.run(t, "due", "--json")); got != "[]" {
		t.Fatalf("a cold miss before the first pass must not schedule a review, due = %s", got)
	}
	if got := f.run(t, "map", "go concurrency"); !strings.Contains(got, "0/5  learning\n") {
		t.Fatalf("map:\n%s", got)
	}
}

func TestTheFirstRecallPassStartsTheSchedule(t *testing.T) {
	f := started(t)
	f.run(t, "record", "go concurrency", "channels", "fail", "--level", "0", "--recall", "--quote", "no idea")
	f.run(t, "record", "go concurrency", "channels", "pass", "--level", "3", "--recall", "--quote", "a send blocks until someone receives")

	f.clock = f.clock.AddDate(0, 0, 2)
	if got := f.run(t, "due", "--count"); got != "1\n" {
		t.Fatalf("the first cold pass must start the calendar, due --count = %s", got)
	}
}

func recalled(t *testing.T, f *fixture, subskill string) {
	t.Helper()
	f.run(t, "record", "go concurrency", subskill, "pass", "--level", "3", "--quote", "prompted answer")
	f.run(t, "record", "go concurrency", subskill, "pass", "--level", "3", "--recall", "--quote", "answer from memory")
}

func TestHomeWithNoTopicsSaysHowToStart(t *testing.T) {
	f := newFixture(t)
	got := f.run(t)
	if !strings.Contains(got, "teach me") {
		t.Fatalf("home must say how to start a topic:\n%s", got)
	}
}

func TestHomeWithNothingDueOffersToContinue(t *testing.T) {
	f := started(t)
	recalled(t, f, "goroutines")

	want := "" +
		"Nothing due today. Next review: goroutines (go concurrency) in 2d.\n" +
		"Continue go concurrency: channels is at 0/5.\n" +
		"\n" +
		"→ peabody study\n"
	if got := f.run(t); got != want {
		t.Fatalf("home:\n%s\nwant:\n%s", got, want)
	}
}

func TestHomeListsReviewsOnceTheyAreDue(t *testing.T) {
	f := started(t)
	recalled(t, f, "goroutines")
	f.clock = f.clock.AddDate(0, 0, 3)

	want := "" +
		"1 review due (~3 min)\n" +
		"  go concurrency  goroutines  overdue 1d\n" +
		"\n" +
		"→ peabody study\n"
	if got := f.run(t); got != want {
		t.Fatalf("home:\n%s\nwant:\n%s", got, want)
	}
}

func TestDueCountIsJustTheNumber(t *testing.T) {
	f := started(t)
	recalled(t, f, "goroutines")
	recalled(t, f, "channels")
	if got := f.run(t, "due", "--count"); got != "0\n" {
		t.Fatalf("today: %q", got)
	}
	f.clock = f.clock.AddDate(0, 0, 2)
	if got := f.run(t, "due", "--count"); got != "2\n" {
		t.Fatalf("two days later: %q", got)
	}
}

func TestMapJSONCarriesWhatTheAgentNeedsToResume(t *testing.T) {
	f := started(t)
	recalled(t, f, "channels")
	f.run(t, "note", "go concurrency", "channels", "thinks closing a channel drains it")

	var got struct {
		Name      string `json:"name"`
		Subskills []struct {
			Name     string   `json:"name"`
			Level    int      `json:"level"`
			Status   string   `json:"status"`
			Notes    []string `json:"notes"`
			Evidence []struct {
				Level  int    `json:"level"`
				Passed bool   `json:"passed"`
				Recall bool   `json:"recall"`
				Quote  string `json:"quote"`
			} `json:"evidence"`
		} `json:"subskills"`
	}
	if err := json.Unmarshal([]byte(f.run(t, "map", "go concurrency", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	ch := got.Subskills[1]
	if ch.Name != "channels" || ch.Level != 3 || ch.Status != "review in 2d" {
		t.Fatalf("channels = %+v", ch)
	}
	if len(ch.Notes) != 1 || ch.Notes[0] != "thinks closing a channel drains it" {
		t.Fatalf("notes = %v", ch.Notes)
	}
	if len(ch.Evidence) != 2 || ch.Evidence[1].Quote != "answer from memory" || !ch.Evidence[1].Recall {
		t.Fatalf("evidence = %+v", ch.Evidence)
	}
}

func TestDueJSONIsAnEmptyArrayWhenNothingIsDue(t *testing.T) {
	f := started(t)
	if got := strings.TrimSpace(f.run(t, "due", "--json")); got != "[]" {
		t.Fatalf("due --json = %s", got)
	}
}

func TestDueJSONListsEachReview(t *testing.T) {
	f := started(t)
	recalled(t, f, "select")
	f.clock = f.clock.AddDate(0, 0, 2)

	var got []struct {
		Topic    string `json:"topic"`
		Subskill string `json:"subskill"`
		Level    int    `json:"level"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal([]byte(f.run(t, "due", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Topic != "go concurrency" || got[0].Subskill != "select" || got[0].Level != 3 || got[0].Status != "due today" {
		t.Fatalf("due = %+v", got)
	}
}

func TestMapWithoutATopicListsEveryTopic(t *testing.T) {
	f := started(t)
	f.run(t, "start", "fsrs", "--subskills", "stability,difficulty", "--project", "peabody")
	recalled(t, f, "goroutines")

	want := "" +
		"go concurrency  ██········  20%\n" +
		"fsrs            ··········  0%   peabody\n"
	if got := f.run(t, "map"); got != want {
		t.Fatalf("map:\n%s\nwant:\n%s", got, want)
	}
}

func TestStudyOpensTheConfiguredAgent(t *testing.T) {
	f := started(t)
	f.installed = []string{"claude", "opencode"}
	if err := os.WriteFile(f.app.config, []byte(`{"harness": "opencode"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f.run(t, "study")
	if len(f.launched) != 3 || f.launched[0] != "/usr/bin/opencode" || f.launched[1] != "--prompt" {
		t.Fatalf("launched %q", f.launched)
	}
}

func TestStudyWithoutConfigUsesTheAgentThatIsInstalled(t *testing.T) {
	f := started(t)
	f.installed = []string{"opencode"}
	f.run(t, "study")
	if len(f.launched) == 0 || f.launched[0] != "/usr/bin/opencode" {
		t.Fatalf("launched %q", f.launched)
	}
}

func TestStudyWithOverridesTheConfig(t *testing.T) {
	f := started(t)
	f.installed = []string{"claude", "opencode"}
	if err := os.WriteFile(f.app.config, []byte(`{"harness": "opencode"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f.run(t, "study", "--with", "claude")
	if len(f.launched) != 2 || f.launched[0] != "/usr/bin/claude" || !strings.Contains(f.launched[1], "peabody") {
		t.Fatalf("launched %q", f.launched)
	}
}

func TestStudyNamesTheAgentsWhenNoneIsInstalled(t *testing.T) {
	f := started(t)
	err := f.runErr(t, "study")
	if !strings.Contains(err.Error(), "claude") || !strings.Contains(err.Error(), "opencode") {
		t.Fatalf("error must name the supported agents, got: %v", err)
	}
}

func TestStudyRefusesAnUnknownAgent(t *testing.T) {
	f := started(t)
	f.installed = []string{"claude"}
	err := f.runErr(t, "study", "--with", "vim")
	if !strings.Contains(err.Error(), "claude, opencode") {
		t.Fatalf("error must list the supported agents, got: %v", err)
	}
}

func TestStudyPromptNamesTheDueReviewsAndWhatToContinue(t *testing.T) {
	f := started(t)
	f.installed = []string{"claude"}
	recalled(t, f, "goroutines")
	f.clock = f.clock.AddDate(0, 0, 2)
	f.run(t, "study")
	prompt := f.launched[1]
	for _, want := range []string{"goroutines (go concurrency)", "continue go concurrency at channels"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt must contain %q:\n%s", want, prompt)
		}
	}
}

func TestStudyPrintShowsTheCommandWithoutRunningIt(t *testing.T) {
	f := started(t)
	f.installed = []string{"claude"}
	got := f.run(t, "study", "--print")
	if f.launched != nil {
		t.Fatalf("--print must not launch, launched %q", f.launched)
	}
	if !strings.HasPrefix(got, "/usr/bin/claude '") {
		t.Fatalf("print = %q", got)
	}
}

func TestSetupWithoutWriteOnlyShowsThePlan(t *testing.T) {
	f := newFixture(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o750); err != nil {
		t.Fatal(err)
	}
	got := f.run(t, "setup")
	if !strings.Contains(got, filepath.Join(home, ".claude", "skills", "peabody", "SKILL.md")) {
		t.Fatalf("setup must show where the skill goes:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills")); !os.IsNotExist(err) {
		t.Fatal("setup without --write wrote files")
	}
}

func TestSetupWriteInstallsTheSkillOnlyForAgentsThatExist(t *testing.T) {
	f := newFixture(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".config", "opencode"), 0o750); err != nil {
		t.Fatal(err)
	}
	f.run(t, "setup", "--write")
	got, err := os.ReadFile(filepath.Join(home, ".config", "opencode", "skills", "peabody", "SKILL.md"))
	if err != nil || !bytes.Equal(got, skillMarkdown) {
		t.Fatalf("skill not installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude")); !os.IsNotExist(err) {
		t.Fatal("an agent that is not installed got a skill directory")
	}
}

func TestSetupWriteInstallsTheNudgePluginForOpenCode(t *testing.T) {
	f := newFixture(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".config", "opencode"), 0o750); err != nil {
		t.Fatal(err)
	}
	f.run(t, "setup", "--write")
	got, err := os.ReadFile(filepath.Join(home, ".config", "opencode", "plugins", "peabody.js"))
	if err != nil || !bytes.Equal(got, pluginSource) {
		t.Fatalf("nudge plugin not installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "plugins")); !os.IsNotExist(err) {
		t.Fatal("an agent without a plugin target got a plugin directory")
	}
}

func TestReviewDaysCountInTheLearnersTimeZone(t *testing.T) {
	f := started(t)
	f.clock = time.Date(2026, 3, 2, 22, 0, 0, 0, time.FixedZone("ART", -3*3600))
	recalled(t, f, "channels")

	got := f.run(t, "map", "go concurrency")
	if !strings.Contains(got, "  channels      ██████····  3/5  review in 2d\n") {
		t.Fatalf("a review two days out at 22:00 local must read 2d:\n%s", got)
	}
}

func TestRecordPrintsTheUpdatedMapSoNoSecondCallIsNeeded(t *testing.T) {
	f := started(t)
	got := f.run(t, "record", "go concurrency", "channels", "pass", "--level", "2", "--quote", "a send blocks until someone receives")

	want := f.run(t, "map", "go concurrency")
	if got != want {
		t.Fatalf("record must print the map it changed:\n%s\nwant:\n%s", got, want)
	}
}

func TestStatsSeparatesLearningChecksFromReviews(t *testing.T) {
	f := started(t)
	f.run(t, "record", "go concurrency", "channels", "pass", "--level", "3", "--recall", "--quote", "a send blocks")
	f.clock = f.clock.AddDate(0, 0, 2)
	f.run(t, "record", "go concurrency", "channels", "pass", "--level", "3", "--recall", "--quote", "range stops at close")
	f.run(t, "record", "go concurrency", "channels", "fail", "--level", "3", "--recall", "--quote", "not sure")
	f.run(t, "record", "go concurrency", "goroutines", "pass", "--level", "2", "--quote", "prompted, not cold")

	want := "" +
		"Cold checks: 3 · 2 pass (66%)\n" +
		"Reviews:     2 · 1 pass (50%)\n" +
		"\n" +
		"week      cold  pass\n" +
		"2026-W10     3     2\n" +
		"\n" +
		"subskill  topic           level  cold  pass\n" +
		"channels  go concurrency    2/5     3     2\n"
	if got := f.run(t, "stats"); got != want {
		t.Fatalf("stats:\n%s\nwant:\n%s", got, want)
	}
}

func TestStatsWithNoEvidenceSaysHowToStart(t *testing.T) {
	f := started(t)
	if got := f.run(t, "stats"); !strings.Contains(got, "teach me") {
		t.Fatalf("stats must say how to start a topic:\n%s", got)
	}
}

func TestNudgeIsSilentWhenNothingIsDue(t *testing.T) {
	f := started(t)
	recalled(t, f, "goroutines")
	if got := f.run(t, "nudge"); got != "" {
		t.Fatalf("nudge must print nothing until a review is due, got %q", got)
	}
}

func TestNudgeNamesTheDueReview(t *testing.T) {
	f := started(t)
	recalled(t, f, "goroutines")
	f.clock = f.clock.AddDate(0, 0, 2)

	want := "1 review due: goroutines (go concurrency).\n"
	if got := f.run(t, "nudge"); got != want {
		t.Fatalf("nudge = %q, want %q", got, want)
	}
}

func TestNudgeCapsALongList(t *testing.T) {
	f := newFixture(t)
	f.run(t, "start", "go concurrency", "--subskills", "a,b,c,d,e")
	for _, sub := range []string{"a", "b", "c", "d", "e"} {
		recalled(t, f, sub)
	}
	f.clock = f.clock.AddDate(0, 0, 2)

	want := "5 reviews due: a (go concurrency), b (go concurrency), c (go concurrency), and 2 more.\n"
	if got := f.run(t, "nudge"); got != want {
		t.Fatalf("nudge = %q, want %q", got, want)
	}
}

func TestStatsJSONCarriesTheNumbers(t *testing.T) {
	f := started(t)
	f.run(t, "record", "go concurrency", "channels", "pass", "--level", "3", "--recall", "--quote", "a send blocks")

	var got struct {
		Cold       int `json:"cold"`
		ColdPass   int `json:"cold_pass"`
		Reviews    int `json:"reviews"`
		ReviewPass int `json:"review_pass"`
		Subskills  []struct {
			Subskill string `json:"subskill"`
			Level    int    `json:"level"`
			Cold     int    `json:"cold"`
			Pass     int    `json:"pass"`
		} `json:"subskills"`
	}
	if err := json.Unmarshal([]byte(f.run(t, "stats", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Cold != 1 || got.ColdPass != 1 || got.Reviews != 0 || got.ReviewPass != 0 {
		t.Fatalf("aggregate = %+v", got)
	}
	if len(got.Subskills) != 1 || got.Subskills[0].Subskill != "channels" || got.Subskills[0].Cold != 1 {
		t.Fatalf("subskills = %+v", got.Subskills)
	}
}

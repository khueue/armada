package cmd

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/ui"
	"github.com/khueue/armada/internal/update"
)

const (
	allRoles = "Roles: admiral, governor, lookout, mutineer, scribe, shipwright, surveyor, swabbie, watch\n"
	keepNote = "Agents in open voyages keep the guide they have read: the change counts for agents started after it.\n"
)

// brief is what the session on the settings would be told now.
func brief(t *testing.T, dir string) string {
	t.Helper()
	session, err := settingsSession(dir)
	if err != nil {
		t.Fatal(err)
	}
	return session.Run.Args[1]
}

func TestSettings(t *testing.T) {
	dir := testkit.Repo(t)
	refused(t, "run \"armada init\" first", dir, "settings")
	if hasFleet(dir) {
		t.Error("settings set up a fleet")
	}
	must(t, dir, "init")
	calls := fakeclaude.Install(t)

	// The command hands Claude the job, and then lists the roles.
	says(t, allRoles, dir, "settings")
	if got := calls(); !strings.HasPrefix(got, "Help me with the settings of Armada in this repo.") {
		t.Errorf("settings calls: %s", got)
	}
	if _, err := armada(t, dir, "settings", "surveyor"); err == nil {
		t.Error("settings takes no name")
	}

	// A role without a description is named: the admiral's list has nothing
	// to say of it.
	planner := role.File(dir, "planner")
	testkit.Write(t, planner, "Just a guide.\n")
	says(t, strings.Replace(allRoles, "scribe", "planner, scribe", 1)+"planner has no description: the admiral has nothing to choose it by.\n", dir, "settings")
	// A file that does not read is said at once. It keeps the next session
	// from nothing: that one is told of it.
	testkit.Write(t, planner, "---\nmodel\n---\n")
	calls()
	refused(t, "planner.md:2", dir, "settings")
	if got := calls(); !strings.Contains(got, "A role file does not read") || !strings.Contains(got, "planner.md:2: want \"name: value\"") || !strings.Contains(got, "Begin with what went wrong") {
		t.Errorf("a session with a broken role file: %s", got)
	}
	// One that cannot be opened also stops the update, and is said once.
	if err := os.Chmod(planner, 0); err != nil {
		t.Fatal(err)
	}
	const shut = "planner.md: permission denied"
	if got := brief(t, dir); strings.Count(got, shut) != 1 {
		t.Errorf("the brief on a file that cannot be opened: %s", got)
	}
	if _, err := armada(t, dir, "settings"); err == nil || strings.Count(err.Error(), shut) != 1 {
		t.Errorf("after a session with a file that cannot be opened: %v", err)
	}
	os.Remove(planner)
	// Who looks for the command that did this before is told of this one.
	if out := must(t, dir, "role", "edit"); !strings.Contains(out, "`armada settings` changes") {
		t.Errorf("role edit: %q", out)
	}

	// It updates the folder first, as the screen does. News is read when the
	// session went well, and what waits is said after it.
	earlier(t, dir, "admiral", nil)
	earlier(t, dir, "surveyor", func(text string) string {
		return strings.Replace(text, "description: An earlier wording. ", "description: Mine. ", 1)
	})
	const waits = "surveyor.md has a new default that does not merge with your changes."
	t.Setenv(fakeclaude.FailEnv, brief(t, dir))
	errOutput(t)
	out, err := armada(t, dir, "settings")
	if err == nil || !strings.Contains(err.Error(), "claude: exit status 1") || !strings.HasSuffix(out, "This build of Armada replaced admiral.md with its new default. "+waits+"\n") {
		t.Errorf("a session that failed: %q, %v", out, err)
	}
	if rec, _, _ := update.Load(dir); rec.Unread == nil {
		t.Error("the news is read after a session that failed")
	}
	t.Setenv(fakeclaude.FailEnv, "")
	says(t, allRoles+waits+"\n", dir, "settings")
	if rec, _, _ := update.Load(dir); rec.Unread != nil {
		t.Error("the news is not read")
	}

	// A folder this build cannot use has no session.
	testkit.Write(t, filepath.Join(folder.Internal(dir), "armada.json"), `{"layout": 99, "version": "v9"}`)
	refused(t, "written by a newer Armada", dir, "settings")
}

// The brief covers all that can be changed, each setting by its name in the code.
func TestSettingsBrief(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	got := brief(t, dir)
	for _, s := range role.Settings {
		if !strings.Contains(got, "\n- \""+s.Name+"\": "+s.Explains+".\n") {
			t.Errorf("the brief lacks the setting %s", s.Name)
		}
	}
	switches := reflect.TypeFor[ui.Switches]()
	for field := range switches.Fields() {
		if name := field.Tag.Get("json"); name == "" || !strings.Contains(got, "\n- \""+name+"\": ") {
			t.Errorf("the brief lacks the switch %q", name)
		}
	}
	// The defaults it names are there, to put a role back to.
	for _, name := range role.Defaults() {
		original := folder.Rel(dir, update.Original(dir, role.Hash(mustDefault(t, name))))
		if !strings.Contains(got, "\n  - "+name+": "+original+"\n") || !testkit.Exists(filepath.Join(dir, original)) {
			t.Errorf("the brief's default of %s", name)
		}
	}
	for _, part := range []string{
		"To rename a role", "To remove a role", "take a file out of the updates", "bring back a default that I deleted", "delete again those I did not ask for",
		`"## For the admiral" in the guide is not the agent's`, "governor.md is a file of another kind",
		"To share them:", `"/voyages/" and "/internal/"`, "To stop sharing them:", "git rm -r --cached --quiet .armada", "git check-ignore -v .armada/roles/admiral.md", "copy those two to a place outside the repo first", "commit, without naming any path", `"git diff --cached --name-only"`,
		".armada/internal/screen.json holds what I turned on", "What is not Armada's to set", `"/effort" in Claude Code`, ".claude/settings.local.json for me alone", "permission mode", "MCP tools",
		"Show me each change to admiral.md", "Change a role file only with my yes. Write nothing but the files in .armada/roles, .armada/.gitignore, .armada/internal/screen.json and the line for .armada/ in the repo's own .gitignore",
	} {
		if !strings.Contains(got, part) {
			t.Errorf("the brief lacks %q", part)
		}
	}
	if strings.Contains(got, "%!") {
		t.Errorf("the brief is not filled in: %s", got)
	}
}

func TestSettingsWithAVoyageOpen(t *testing.T) {
	dir, _ := started(t, "one")
	surveyor := role.File(dir, "surveyor")

	// A session that changes no role file has nothing to say of the voyage.
	says(t, allRoles, dir, "settings")
	// One that changes a file says that the agents under way have the old guide.
	t.Setenv(fakeclaude.EditEnv, surveyor)
	says(t, allRoles+keepNote, dir, "settings")
	// A paused voyage has no agent to tell.
	t.Setenv(fakeclaude.EditEnv, "")
	must(t, dir, "pause", "one")
	t.Setenv(fakeclaude.EditEnv, surveyor)
	says(t, allRoles, dir, "settings")
}

// The screen's key has the same session, and gets the switches it set. In Rex the
// panes beside the tree close first.
func TestSettingsFromTheScreen(t *testing.T) {
	dir, _ := started(t, "one")
	session, err := screenActions(dir, false).Settings()
	if err != nil {
		t.Fatal(err)
	}
	testkit.Write(t, role.File(dir, "planner"), "Just a guide.\n")
	testkit.Write(t, switchesFile(dir), `{"keys": true, "details": false}`)
	want := ui.Settled{Said: "planner has no description: the admiral has nothing to choose it by.\n" + strings.TrimSuffix(keepNote, "\n"), Switches: ui.Switches{Keys: true}}
	if got, err := session.After(session.Run.Run()); err != nil || got != want {
		t.Errorf("after the session: %+v, %v", got, err)
	}

	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside("l=admiral · one", "u=my notes"))
	act := screenActions(dir, true)
	if _, err := act.Settings(); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "window ls --json\nblock close block:l\n" {
		t.Errorf("settings in Rex: %s", got)
	}
	fakerex.SetWindows(t, "")
	if _, err := act.Settings(); err == nil {
		t.Error("settings with Rex failing: no error")
	}
}

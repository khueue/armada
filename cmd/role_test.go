package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/testkit"
)

func TestGuideAndRoles(t *testing.T) {
	dir := testkit.Repo(t)
	refused(t, "armada init", dir, "guide")
	if out, err := armada(t, dir, "init"); err != nil || !strings.Contains(out, "Roles written to .armada/roles: admiral, governor, lookout, mutineer, scribe, shipwright, surveyor, swabbie, watch\n") {
		t.Errorf("init: %q, %v", out, err)
	}
	file := func(role string) string { return filepath.Join(dir, ".armada", "roles", role+".md") }
	// The watch comes turned off: the admiral's list names it only as
	// that, until its file turns it on.
	if out, err := armada(t, dir, "guide"); err != nil || strings.Contains(out, "- `watch`") || !strings.HasSuffix(out, "\n\nTurned off in their files, and not yours to write to: `watch`.\n") {
		t.Errorf("guide with the watch as it comes: %q, %v", out, err)
	}
	testkit.Write(t, file("watch"), strings.Replace(testkit.Read(t, file("watch")), "enabled: false\n", "enabled: true\n", 1))

	// A role is its file: what is edited there is what Armada uses, and
	// init leaves it alone.
	text := "---\ndescription: Reads plans.\n# a note\nmodel: haiku\ntools: Read, Grep\n---\n\nYou read plans.\n"
	for _, name := range []string{"planner", "surveyor"} {
		testkit.Write(t, file(name), text)
	}
	if out, err := armada(t, dir, "init"); err != nil || strings.Contains(out, "Roles written") {
		t.Errorf("second init: %q, %v", out, err)
	}
	// How letters are read and written follows every guide but the admiral's
	// and the governor's, whoever wrote it.
	for _, name := range []string{"planner", "surveyor"} {
		says(t, "You read plans.\n\n"+role.Letters, dir, "guide", name)
	}
	// The admiral's guide ends with the roles it can write to. The
	// governor is not one: it is no part of a voyage.
	out, err := armada(t, dir, "guide")
	if err != nil || !strings.Contains(out, "# Armada: the admiral") || strings.Contains(out, "description:") ||
		!strings.Contains(out, "- `planner`: Reads plans.\n- `scribe`: ") || !strings.Contains(out, "- `surveyor`: Reads plans.\n- `swabbie`: ") ||
		strings.Contains(out, "- `admiral`") || strings.Contains(out, "- `governor`") || strings.Contains(out, role.Letters) {
		t.Errorf("guide: %q, %v", out, err)
	}
	// A role's section for the admiral is in the admiral's list, under the
	// role's line, and not in the role's own guide.
	if !strings.Contains(out, "of working with it.\n\n- `") || strings.Contains(out, "Turned off") || !strings.Contains(out, "Changes nothing.\n\n  Send it last, with the PR,") || !strings.HasSuffix(out, "builds, and you push the fix. Review comments it writes of go to the user\n  first.\n") {
		t.Errorf("guide with the watch's note: %q", out)
	}
	testkit.Write(t, file("planner"), "---\ndescription: Reads plans.\n---\n\nYou read plans.\n\n## For the admiral\n\nSend it first.\n\nThen wait.\n")
	says(t, "You read plans.\n\n"+role.Letters, dir, "guide", "planner")
	if out, err := armada(t, dir, "guide"); err != nil || !strings.Contains(out, "- `planner`: Reads plans.\n\n  Send it first.\n\n  Then wait.\n\n- `scribe`: ") {
		t.Errorf("guide with the planner's note: %q, %v", out, err)
	}
	if out, err := armada(t, dir, "guide", "watch"); err != nil || strings.Contains(out, "For the admiral") || strings.Contains(out, "Send it last") {
		t.Errorf("guide watch: %q, %v", out, err)
	}
	testkit.Write(t, file("planner"), text)

	// The governor's guide is its own, with no list of roles.
	if out, err := armada(t, dir, "guide", "governor"); err != nil || !strings.HasPrefix(out, "# Armada: the governor\n") || strings.Contains(out, "## Roles") || strings.Contains(out, role.Letters) {
		t.Errorf("guide governor: %q, %v", out, err)
	}
	out, err = armada(t, dir, "role", "ls")
	if err != nil || !strings.HasPrefix(out, "admiral\n  model: default\n  tools: all\n") ||
		!strings.Contains(out, "shipwright\n  model: default\n  tools: Read, Edit, Write, Bash, Grep, Glob\n") ||
		!strings.Contains(out, "planner\n  model: haiku\n  tools: Read, Grep\n  Reads plans.\n") {
		t.Errorf("role ls: %q, %v", out, err)
	}

	// A role that is turned off is not on the admiral's list, and role ls
	// says so. Its guide still prints, for whoever wants to read it.
	testkit.Write(t, file("planner"), strings.Replace(text, "tools: Read, Grep\n", "tools: Read, Grep\nenabled: false\n", 1))
	if out, err := armada(t, dir, "guide"); err != nil || strings.Contains(out, "- `planner`") || !strings.Contains(out, "- `surveyor`: ") || !strings.HasSuffix(out, "\n\nTurned off in their files, and not yours to write to: `planner`.\n") {
		t.Errorf("guide with a role turned off: %q, %v", out, err)
	}
	kept := testkit.Read(t, file("surveyor"))
	testkit.Write(t, file("surveyor"), strings.Replace(kept, "---\n", "---\nenabled: false\n", 1))
	if out, err := armada(t, dir, "guide"); err != nil || !strings.HasSuffix(out, "first.\n\nTurned off in their files, and not yours to write to: `planner`, `surveyor`.\n") {
		t.Errorf("guide with two roles turned off: %q, %v", out, err)
	}
	testkit.Write(t, file("surveyor"), kept)
	// With every role turned off, the list says so in place of its head.
	files, _ := filepath.Glob(file("*"))
	all := map[string]string{}
	for _, f := range files {
		if name := strings.TrimSuffix(filepath.Base(f), ".md"); name != "admiral" && name != "governor" {
			all[f] = testkit.Read(t, f)
			if strings.Contains(all[f], "enabled: false") {
				continue
			}
			off := strings.Replace(all[f], "enabled: true", "enabled: false", 1)
			if off == all[f] {
				off = strings.Replace(off, "---\n", "---\nenabled: false\n", 1)
			}
			testkit.Write(t, f, off)
		}
	}
	if out, err := armada(t, dir, "guide"); err != nil || strings.Contains(out, "The roles you can write to") ||
		!strings.Contains(out, "\n## Roles\n\nNo role is on in `.armada/roles/` in the main checkout: there is none you can write to.\n\nTurned off in their files, and not yours to write to: `lookout`, ") {
		t.Errorf("guide with every role turned off: %q, %v", out, err)
	}
	for f, text := range all {
		testkit.Write(t, f, text)
	}
	if out, err := armada(t, dir, "role", "ls"); err != nil || !strings.Contains(out, "planner (turned off)\n  model: haiku\n") || strings.Contains(out, "surveyor (turned off)") {
		t.Errorf("role ls with a role turned off: %q, %v", out, err)
	}
	says(t, "You read plans.\n\n"+role.Letters, dir, "guide", "planner")
	// The admiral and the governor cannot be turned off, nor said to be on.
	for _, name := range []string{"admiral", "governor"} {
		kept := testkit.Read(t, file(name))
		for _, value := range []string{"true", "false"} {
			testkit.Write(t, file(name), strings.Replace(kept, "---\n", "---\nenabled: "+value+"\n", 1))
			refused(t, name+".md:2: the "+name+" cannot be turned off", dir, "role", "ls")
		}
		testkit.Write(t, file(name), kept)
	}

	// A file without settings is all guide; a broken one names its line.
	testkit.Write(t, file("planner"), "Just a guide.\n")
	says(t, "Just a guide.\n\n"+role.Letters, dir, "guide", "planner")
	for text, want := range map[string]string{
		"---\nmodel: x\ncolour: red\n---\n": "planner.md:3: unknown setting \"colour\"",
		"---\nmodel\n---\n":                 "planner.md:2: want \"name: value\"",
		"---\nmodel: x\n":                   "planner.md:1: the settings start",
	} {
		testkit.Write(t, file("planner"), text)
		refused(t, want, dir, "role", "ls")
	}
	os.Remove(file("planner"))
	for _, name := range []string{"captain", "No/Such"} {
		if _, err := armada(t, dir, "guide", name); err == nil {
			t.Errorf("want an error for the role %s", name)
		}
	}

	// role edit hands Claude the job, in the main checkout.
	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t)
	says(t, "Roles: admiral, governor, lookout, mutineer, scribe, shipwright, surveyor, swabbie, watch\n", dir, "role", "edit")
	if got := calls(); !strings.HasPrefix(got, "Help me work on the Armada roles") || !strings.Contains(got, "governor.md") || !strings.Contains(got, `"## For the admiral" is what the admiral is told`) || !strings.Contains(got, "First read the files in "+role.Folder+",") {
		t.Errorf("role edit calls: %s", got)
	}
	if _, err := armada(t, dir, "role", "edit", "surveyor"); err == nil {
		t.Error("role edit takes no name")
	}
	// A role without a description is named: the admiral's list has
	// nothing to say of it.
	testkit.Write(t, file("planner"), "Just a guide.\n")
	if out, err := armada(t, dir, "role", "edit"); err != nil ||
		out != "Roles: admiral, governor, lookout, mutineer, planner, scribe, shipwright, surveyor, swabbie, watch\nplanner has no description: the admiral has nothing to choose it by.\n" {
		t.Errorf("role edit with a role without a description: %q, %v", out, err)
	}
	// A file that came out broken is said at once.
	testkit.Write(t, file("planner"), "---\nmodel\n---\n")
	refused(t, "planner.md:2", dir, "role", "edit")
	os.Remove(file("planner"))
	// Without the admiral's file no voyage starts.
	os.Remove(file("admiral"))
	refused(t, "no role \"admiral\"", dir, "new", "x", "--base", "main")
}

func TestRoleEditWithAVoyageOpen(t *testing.T) {
	dir, _ := started(t, "one")
	const note = "Agents in open voyages keep the guide they have read"

	// A session that changes no role file has nothing to say of the voyage.
	if out, err := armada(t, dir, "role", "edit"); err != nil || strings.Contains(out, note) {
		t.Errorf("role edit that changed nothing: %q, %v", out, err)
	}
	// One that changes a file says that the agents under way have the old guide.
	t.Setenv(fakeclaude.EditEnv, filepath.Join(dir, ".armada", "roles", "surveyor.md"))
	if out, err := armada(t, dir, "role", "edit"); err != nil || !strings.HasPrefix(out, "Roles: ") || !strings.Contains(out, note) {
		t.Errorf("role edit that changed a role: %q, %v", out, err)
	}
	// A paused voyage has no agent to tell.
	t.Setenv(fakeclaude.EditEnv, "")
	must(t, dir, "pause", "one")
	t.Setenv(fakeclaude.EditEnv, filepath.Join(dir, ".armada", "roles", "surveyor.md"))
	if out, err := armada(t, dir, "role", "edit"); err != nil || strings.Contains(out, note) {
		t.Errorf("role edit with every voyage paused: %q, %v", out, err)
	}
}

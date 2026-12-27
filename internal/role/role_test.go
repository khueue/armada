package role

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/testkit"
)

func TestParse(t *testing.T) {
	// Settings on top, between two lines of "---"; the rest is the guide.
	r, err := Parse("---\ndescription: Reviews the PR. Does not edit.\n\n# model: opus\n model : haiku \ntools: Read,  Bash ,Grep,\n---\n\n\nYou review.\n\n---\nnot settings\n")
	if err != nil {
		t.Fatal(err)
	}
	if r.Description != "Reviews the PR. Does not edit." || r.Model != "haiku" || !slices.Equal(r.Tools, []string{"Read", "Bash", "Grep"}) ||
		r.Guide != "You review.\n\n---\nnot settings\n" {
		t.Errorf("got %+v", r)
	}

	// A value may hold a colon, and a file without settings is all guide.
	if r, err := Parse("---\ndescription: Two things: this and that.\n---\nGuide.\n"); err != nil || r.Description != "Two things: this and that." {
		t.Errorf("a colon in a value: %+v, %v", r, err)
	}
	for _, text := range []string{"Just a guide.\n", "\n\nJust a guide.\n", ""} {
		r, err := Parse(text)
		if err != nil || r.Guide != strings.TrimLeft(text, "\n") || r.Description != "" || r.Model != "" || r.Tools != nil {
			t.Errorf("%q: %+v, %v", text, r, err)
		}
	}
	// A role is on unless its file says "enabled: false".
	for text, off := range map[string]bool{"Guide.\n": false, "---\nenabled: true\n---\n": false, "---\n enabled : false \n---\n": true} {
		if r, err := Parse(text); err != nil || r.Off != off {
			t.Errorf("%q: %+v, %v", text, r, err)
		}
	}
	// Settings with nothing under them leave the guide empty.
	if r, err := Parse("---\nmodel: opus\n---"); err != nil || r.Model != "opus" || r.Guide != "" {
		t.Errorf("settings only: %+v, %v", r, err)
	}

	// The section for the admiral is taken out of the guide, wherever it
	// is, up to the next heading of its level or above. A "## " in a code
	// block is no heading.
	for text, want := range map[string][2]string{
		"---\nmodel: x\n---\n# R\n\nDo.\n\n## For the admiral\n\nSend it.\n\nLast.\n": {"# R\n\nDo.\n", "Send it.\n\nLast."},
		"# R\n\n## For the admiral\nSend it.\n### Why\nSo.\n\n## Do\n\n- this\n":      {"# R\n\n## Do\n\n- this\n", "Send it.\n### Why\nSo."},
		"## For the admiral  \n\nSend it.\n```\n## not a heading\n```\n# Next\n":      {"# Next\n", "Send it.\n```\n## not a heading\n```"},
		"# R\n\n## For the admirals\n\nStays.\n":                                      {"# R\n\n## For the admirals\n\nStays.\n", ""},
		"# R\n\n```\n## For the admiral\n```\n":                                       {"# R\n\n```\n## For the admiral\n```\n", ""},
	} {
		r, err := Parse(text)
		if err != nil || r.Guide != want[0] || r.Note != want[1] {
			t.Errorf("%q: guide %q, note %q, %v", text, r.Guide, r.Note, err)
		}
	}

	// What is wrong is said with the number of its line.
	for text, want := range map[string]string{
		"---\nmodel: x\n\ncolour: red\n---\n": `4: unknown setting "colour": the settings are description, model, tools, enabled and default`,
		"---\nenabled: yes\n---\n":            `2: "enabled" is true or false, not "yes"`,
		"---\nenabled:\n---\n":                `2: "enabled" is true or false, not ""`,
		"---\nstage: review\n---\n":           `2: unknown setting "stage"`,
		"---\n# fine\nmodel\n---\n":           `3: want "name: value", got "model"`,
		"---\nmodel: x\n":                     `1: the settings start with "---" and have no closing "---"`,
	} {
		if _, err := Parse(text); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q: %v, want %s", text, err, want)
		}
	}
}

func TestDefaultsNameNoOtherRole(t *testing.T) {
	// A role is added or removed with its own file: the admiral's guide
	// names no role, and a role's file names none but its own and the
	// admiral, the governor's being no role of a voyage.
	for _, name := range Defaults() {
		if name == Governor {
			continue
		}
		text, _ := Default(name)
		r, err := Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		for _, other := range Defaults() {
			if other == name || other == Admiral || other == Governor {
				continue
			}
			if regexp.MustCompile(`\b` + other + `\b`).MatchString(r.Description + r.Guide + r.Note) {
				t.Errorf("%s.md names the %s", name, other)
			}
		}
	}
}

func TestCheckName(t *testing.T) {
	for _, name := range []string{"surveyor", "a", "db-migrator", "tester2"} {
		if err := CheckName(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"", "Surveyor", "2fast", "-x", "a_b", "a b", "a/b", "../x", "a.md"} {
		if err := CheckName(name); err == nil {
			t.Errorf("want an error for %q", name)
		}
	}
}

func TestDefaults(t *testing.T) {
	// The files Armada comes with, written as a set-up writes them: each
	// with its mark.
	root := t.TempDir()
	if got := Defaults(); !slices.Equal(got, []string{"admiral", "governor", "lookout", "mutineer", "scribe", "shipwright", "surveyor", "swabbie", "watch"}) {
		t.Fatalf("defaults: %v", got)
	}
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range Defaults() {
		text, ok := Default(name)
		if !ok || os.WriteFile(File(root, name), []byte(Mark(text)), 0o644) != nil {
			t.Fatalf("the default of %s", name)
		}
	}
	if _, ok := Default("planner"); ok {
		t.Error("a default for a role Armada does not come with")
	}
	roles, err := Load(root)
	if err != nil || len(roles) != len(Defaults()) {
		t.Fatalf("roles: %+v, %v", roles, err)
	}
	for _, r := range roles {
		// The roles the admiral directs get how letters are written from
		// Armada, and none says it itself.
		if r.Name != Admiral && r.Name != Governor {
			if strings.Contains(r.Guide, "## Letters") {
				t.Errorf("%s: its guide says what Armada adds", r.Name)
			}
			r.Guide += "\n" + Letters
		}
		// Every one says how a letter is written.
		if words := strings.Join(strings.Fields(r.Guide), " "); !strings.Contains(words, "Write letters in plain English. Open with what the letter is") ||
			!strings.Contains(words, "what you need from the reader. Leave out what the reader does not need, and nothing that they do.") ||
			!strings.Contains(words, "`armada inbox`") || !strings.Contains(words, "A long inbox may be cut: each letter's path is there, to read it whole.") {
			t.Errorf("%s: its guide does not say how to write letters", r.Name)
		}
		// The guides share a shape: who the agent is, what it does and
		// what it does not.
		if !strings.Contains(r.Guide, "\nYou are the "+r.Name) || !strings.Contains(r.Guide, "\n## Do\n") || !strings.Contains(r.Guide, "\n## Don't\n") {
			t.Errorf("%s: its guide has another shape", r.Name)
		}
		// Each says what it is for, and runs on the user's default model
		// until the user takes the "#" off its model line.
		data, _ := os.ReadFile(File(root, r.Name))
		if r.Description == "" || r.Model != "" || !strings.Contains(string(data), "\n# model: ") {
			t.Errorf("%s: description %q, model %q", r.Name, r.Description, r.Model)
		}
		// The roles of a voyage say whether they are on: all but the
		// watch are. The admiral and the governor cannot be turned off,
		// and say nothing.
		on, off := strings.Contains(string(data), "\nenabled: true\n"), strings.Contains(string(data), "\nenabled: false\n")
		if r.Off != (r.Name == "watch") || r.Off != off || (on || off) == (r.Name == Admiral || r.Name == Governor) {
			t.Errorf("%s: off %v, an enabled line %v %v", r.Name, r.Off, on, off)
		}
		if r.Name == Admiral || r.Name == Governor {
			continue
		}
		// The roles the admiral directs are told to end on a letter, and to
		// hand over what a later reader needs.
		if words := strings.Join(strings.Fields(r.Guide), " "); !strings.Contains(words, "End on a letter with the whole result:") ||
			!strings.Contains(r.Guide, "\narmada send admiral - <<'LETTER'\n") || !strings.Contains(words, "Write to any other role, unless a melee is on.") ||
			!strings.Contains(words, "unless the admiral or the user says otherwise") ||
			!strings.Contains(words, "what someone who picks this up later needs to know") {
			t.Errorf("%s: its guide does not say how it writes to the admiral", r.Name)
		}
	}
	// The admiral's guide explains what it cannot know by itself: the
	// commands, what "armada wait" answers, and a first letter from the
	// governor.
	admiral, _ := Find(root, Admiral)
	for _, text := range []string{"\narmada send <role> - <<'LETTER'\n", "`armada inbox`", "`armada wait`", "`armada wait --past <role>...`", "\n- You have unread letters.", "\n- An agent waits for the user in the middle of a turn", "\n- Nobody is at work.", "`armada stop <role>...`", "`armada rename <name>`", "`armada pr`", "`armada pause <name>`", "`armada send governor -`", "`armada guide <role>`", "**A first letter from `user`** is the text that `armada new` was given"} {
		if !strings.Contains(admiral.Guide, text) {
			t.Errorf("the admiral's guide lacks %q", text)
		}
	}

	// A melee is words alone: the admiral's guide says how to call one, and
	// what every role is told of letters says what it does in one.
	if words := strings.Join(strings.Fields(admiral.Guide), " "); !strings.Contains(words, "**A melee** is the whole crew at work at once") || !strings.Contains(words, "never on your own judgment") {
		t.Error("the admiral's guide does not say when to call a melee")
	}
	if words := strings.Join(strings.Fields(Letters), " "); !strings.Contains(words, "## A melee") || !strings.Contains(words, "One is on from when a letter from the admiral says so until one says that it is off.") {
		t.Error("the roles are not told what a melee is")
	}
	if words := strings.Join(strings.Fields(admiral.Guide), " "); !strings.Contains(words, "An agent that owes nothing is not thereby done") {
		t.Error("the admiral's guide takes an agent that owes nothing for done")
	}

	// The user says yes once, on the plan, and until then nothing changes.
	for _, text := range []string{"Get one yes from the user, on the plan. Until then the work is read-only:", "change no tracked file, commit or remote system, and leave no file behind"} {
		if !strings.Contains(strings.Join(strings.Fields(admiral.Guide), " "), text) {
			t.Errorf("the admiral's guide lacks %q", text)
		}
	}

	// What a later reader needs is in the voyage's folder, and the governor
	// knows where.
	for _, text := range []string{"write `summary.md` in the voyage's folder: what was asked for, what the user decided,", "Tell the user the same, shorter.", "what the roles say that a later reader needs"} {
		if !strings.Contains(strings.Join(strings.Fields(admiral.Guide), " "), text) {
			t.Errorf("the admiral's guide lacks %q", text)
		}
	}

	// The governor starts, pauses, archives, resumes and forgets voyages,
	// makes small changes itself and answers questions. It has every tool,
	// the user's connectors among them: a ticket is read with whatever reads
	// it.
	governor, _ := Find(root, Governor)
	if len(governor.Tools) != 0 || !strings.Contains(governor.Guide, "armada new <name> [--base <branch>] -- ") || !strings.Contains(governor.Guide, "armada forget <name>\n") {
		t.Errorf("the governor: tools %v", governor.Tools)
	}
	// The two that talk to the user keep an open question in sight, and know
	// what the tree is.
	// Nothing tells them later of a letter that came while their session did
	// not run or they were on a prompt, so they look when a turn starts and
	// before it ends.
	for _, r := range []Role{admiral, governor} {
		words := strings.Join(strings.Fields(r.Guide), " ")
		for _, text := range []string{"end on the question again", "when a turn starts, and before you end one", "not told of a letter that comes while your session does not run, while you are on a permission prompt", "The tree is Armada's screen, where the user sees every voyage."} {
			if !strings.Contains(words, text) {
				t.Errorf("%s: its guide lacks %q", r.Name, text)
			}
		}
	}
	// It writes to admirals from the main checkout, which names no voyage.
	if !strings.Contains(governor.Guide, "\narmada send --voyage <name> admiral - <<'LETTER'\n") || !strings.Contains(governor.Guide, "\n- Write to a voyage's roles: only to its admiral.\n") {
		t.Error("the governor's guide: letters")
	}
	if !strings.Contains(governor.Guide, "`summary.md`") {
		t.Error("the governor's guide: a voyage's summary")
	}
	// It makes a small change itself, offers a voyage and then a branch for
	// a larger one, and commits and pushes on the user's word.
	flat := strings.Join(strings.Fields(governor.Guide), " ")
	for _, text := range []string{
		"Make a small one straight away, here in the main checkout, and say what you changed.",
		"offer a voyage first, and if they do not want one, a branch, and wait for their answer. Commit when they ask you to, on the branch the checkout is on.",
		"Touch the user's uncommitted changes in the main checkout, unless the user says so. Commit only files you changed yourself, by name.",
		"For work on Armada's roles and settings, point the user to `s` in the tree", "such as turning a role on, you may still make. Run `armada role ls` after it",
		"Push or open a PR, unless the user says so.", "Get past git when it refuses",
	} {
		if !strings.Contains(flat, text) {
			t.Errorf("the governor's guide lacks %q", text)
		}
	}
	// Most of a resumed voyage's agents can stay stopped.
	if !strings.Contains(strings.Join(strings.Fields(governor.Guide), " "), "The rest stay `stopped` until their next letter") {
		t.Error("the governor's guide: who comes back on a resume")
	}
	// It resumes without showing the voyage, which would take its place
	// beside the tree, and removal stays the user's.
	if !strings.Contains(governor.Guide, "\narmada pause [--idle] <name>\narmada archive <name>\narmada resume <name>\n") ||
		!strings.Contains(governor.Guide, "\n- Delete a voyage. The user does that with `d`") {
		t.Error("the governor's guide: pausing, archiving, resuming and removing")
	}

	// The roles that only read have no tool to edit with; the others are
	// not fenced in a way that stops their work.
	tools := map[string][]string{}
	for _, r := range roles {
		tools[r.Name] = r.Tools
	}
	for _, name := range []string{"mutineer", "surveyor"} {
		if len(tools[name]) == 0 || slices.Contains(tools[name], "Edit") || slices.Contains(tools[name], "Write") {
			t.Errorf("%s can edit: %v", name, tools[name])
		}
	}
	if !slices.Contains(tools["shipwright"], "Edit") || !slices.Contains(tools["shipwright"], "Write") {
		t.Errorf("the shipwright cannot edit: %v", tools["shipwright"])
	}
	if len(tools[Admiral]) != 0 {
		t.Errorf("the admiral's tools: %v", tools[Admiral])
	}

	// A file of the user's own reads as before.
	testkit.Write(t, File(root, "surveyor"), "Mine.\n")
	if r, err := Find(root, "surveyor"); err != nil || r.Guide != "Mine.\n" || r.Name != "surveyor" || r.Default != "" {
		t.Errorf("the edited role: %+v, %v", r, err)
	}
}

func TestMark(t *testing.T) {
	// Every default takes a mark as the last of its settings, reads with
	// it, and comes back as it was without it: the mark of a file nobody
	// changed is the hash of the rest.
	for _, name := range Defaults() {
		text, _ := Default(name)
		marked := Mark(text)
		rest, mark := Unmark(marked)
		if marked == text || rest != text || mark != Hash(text) || len(mark) != 12 {
			t.Errorf("%s: mark %q", name, mark)
		}
		if !strings.Contains(marked, "\ndefault: "+mark+"\n---\n") {
			t.Errorf("%s: the mark is not the last setting", name)
		}
		if r, err := Parse(marked); err != nil || r.Default != mark || r.Description == "" {
			t.Errorf("%s marked: %+v, %v", name, r, err)
		}
	}
	// A changed file keeps its mark, which then is not its hash.
	rest, mark := Unmark("---\ndescription: Mine.\n default : abc \nmodel: x\n---\n\nGuide.\n")
	if rest != "---\ndescription: Mine.\nmodel: x\n---\n\nGuide.\n" || mark != "abc" || Hash(rest) == mark {
		t.Errorf("a changed file: %q, %q", rest, mark)
	}
	// A file without a mark, or without settings, is whole and has none:
	// a line in the guide that looks like one is guide.
	for _, text := range []string{
		"---\ndescription: Mine.\n---\n\ndefault: abc\n",
		"default: abc\nGuide.\n",
		"---\ndefault: abc\nno end\n",
		"",
	} {
		if rest, mark := Unmark(text); rest != text || mark != "" {
			t.Errorf("%q: %q, %q", text, rest, mark)
		}
	}
	// A text without settings takes no mark.
	if got := Mark("Guide.\n"); got != "Guide.\n" {
		t.Errorf("a text without settings: %q", got)
	}
}

func TestIsMark(t *testing.T) {
	if !IsMark(Hash("a default")) {
		t.Errorf("%s is no mark", Hash("a default"))
	}
	for _, other := range []string{"", "aaa", "0123456789ag", "0123456789AB", "0123456789abc", "0123456789ab\n"} {
		if IsMark(other) {
			t.Errorf("%q is a mark", other)
		}
	}
}

func TestLoadAndFind(t *testing.T) {
	root := t.TempDir()
	if roles, err := Load(root); err != nil || len(roles) != 0 {
		t.Errorf("without a roles folder: %+v, %v", roles, err)
	}
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"zeta.md":    "---\ndescription: Last.\n---\nZ.\n",
		"admiral.md": "Leads.\n",
		"aaa.md":     "First by name.\n",
		"notes.txt":  "not a role",
	} {
		testkit.Write(t, filepath.Join(Dir(root), name), text)
	}
	// The admiral first, the others by name; only .md files are roles.
	roles, err := Load(root)
	if err != nil || len(roles) != 3 || roles[0].Name != "admiral" || roles[1].Name != "aaa" || roles[2].Name != "zeta" || roles[2].Description != "Last." {
		t.Errorf("roles: %+v, %v", roles, err)
	}

	// A role that is not there is said with its file, from the repo's root.
	_, err = Find(root, "captain")
	if err == nil || err.Error() != `no role "captain": `+filepath.Join(".armada", "roles", "captain.md")+" does not exist: the roles are aaa, admiral, zeta" {
		t.Errorf("a role without a file: %v", err)
	}
	// One Armada comes with is written again by init, which the error says.
	if _, err := Find(root, "governor"); err == nil || !strings.HasSuffix(err.Error(), "(`armada init` writes the roles Armada comes with)") {
		t.Errorf("a default without a file: %v", err)
	}
	empty := t.TempDir()
	if _, err := Find(empty, "captain"); err == nil || !strings.HasSuffix(err.Error(), "does not exist, and "+Folder+" has no roles") {
		t.Errorf("a repo without roles: %v", err)
	}
	if _, err := Find(root, "../admiral"); err == nil || !strings.Contains(err.Error(), "invalid role name") {
		t.Errorf("a name that is a path: %v", err)
	}

	// A role that is turned off reads, and is refused for an agent with
	// what turns it on.
	testkit.Write(t, File(root, "zeta"), "---\ndescription: Last.\nenabled: false\n---\nZ.\n")
	if r, err := Find(root, "zeta"); err != nil || !r.Off {
		t.Errorf("a role turned off: %+v, %v", r, err)
	}
	if _, err := FindEnabled(root, "zeta"); err == nil || err.Error() != `role "zeta" is turned off: "enabled: true" in `+filepath.Join(".armada", "roles", "zeta.md")+" turns it on" {
		t.Errorf("a role turned off, for an agent: %v", err)
	}
	if r, err := FindEnabled(root, "aaa"); err != nil || r.Off {
		t.Errorf("a role that is on: %+v, %v", r, err)
	}
	if _, err := FindEnabled(root, "captain"); err == nil || !strings.HasPrefix(err.Error(), `no role "captain"`) {
		t.Errorf("a role without a file, for an agent: %v", err)
	}
	// The admiral cannot be turned off: its line is an error, on or off.
	admiral := File(root, Admiral)
	for _, value := range []string{"true", "false"} {
		testkit.Write(t, admiral, "---\n# note\nenabled: "+value+"\n---\nLeads.\n")
		if _, err := Load(root); err == nil || err.Error() != admiral+`:3: the admiral cannot be turned off: leave out the "enabled" setting` {
			t.Errorf("the admiral, enabled: %s: %v", value, err)
		}
	}
	testkit.Write(t, admiral, "Leads.\n")

	// A file that does not read well stops the whole list, and names itself.
	broken := File(root, "broken")
	testkit.Write(t, broken, "---\nmodel\n---\n")
	if _, err := Load(root); err == nil || !strings.HasPrefix(err.Error(), broken+":2: ") {
		t.Errorf("a broken file in the list: %v", err)
	}
	if _, err := Find(root, "broken"); err == nil || !strings.HasPrefix(err.Error(), broken+":2: ") {
		t.Errorf("a broken file: %v", err)
	}
}

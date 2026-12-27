package cmd

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakegh"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

// knock is the call that hands the session with the short id the prompt.
func knock(id string) string {
	return "--resume " + id + "-full " + knockPrompt + "\n"
}

// inboxed is how "armada inbox" prints the letter in the file. of is ""
// or, for the governor, ", voyage " and its name.
func inboxed(t *testing.T, file, of string) string {
	t.Helper()
	number, from, _ := strings.Cut(strings.TrimSuffix(filepath.Base(file), ".md"), "-")
	return "--- Letter " + strings.TrimLeft(number, "0") + " from " + from + of + ": " + file + "\n\n" + strings.TrimSpace(testkit.Read(t, file)) + "\n\n"
}

func TestVoyageLife(t *testing.T) {
	dir := testkit.Repo(t)
	calls := fakeclaude.Install(t)
	must(t, dir, "init")

	// New: a worktree, a folder and an admiral, whose first letter is what
	// the user said.
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	if _, err := armada(t, dir, "new", "bad name"); err == nil {
		t.Error("want an error for a bad name")
	}
	must(t, dir, "new", "group/one", "--base", "main", "--", "the", "ticket")
	if _, err := armada(t, dir, "new", "group/one", "--base", "main"); err == nil {
		t.Error("want an error for a voyage that exists")
	}
	worktree := worktreeOf(t, dir, "group/one")
	one := func() voyage.Voyage { return find(t, dir, "group/one") }
	v := one()
	if v.Branch != "group/one" || v.Base != "main" || v.Agents["admiral"].SessionID != "aaaaaaaa-full" || v.Agents["admiral"].Told != 1 {
		t.Errorf("voyage: %+v", v)
	}
	if got := calls(); !strings.Contains(got, "--bg -n group/one -- You are the admiral") || !strings.Contains(got, "Its folder is "+v.Folder) ||
		!strings.Contains(got, "You have a letter in your inbox, "+v.Inbox("admiral")+": run `armada inbox`.") || strings.Contains(got, "the ticket") {
		t.Errorf("calls: %s", got)
	}
	first := filepath.Join(v.Inbox("admiral"), "001-user.md")
	if got := testkit.Read(t, first); got != "the ticket\n" {
		t.Errorf("the first letter: %q", got)
	}
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "admiral       ● working  ✉ 1\n") {
		t.Errorf("status: %s", out)
	}
	by(t, "aaaaaaaa")
	says(t, "1 unread letter:\n\n--- Letter 1 from user: "+first+"\n\nthe ticket\n\n", worktree, "inbox")
	says(t, "No unread letters.\n", worktree, "inbox")

	// A letter to a role without an agent starts it, with the model and the
	// tools of the role's file.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	roleFile := filepath.Join(dir, ".armada", "roles", "surveyor.md")
	testkit.Write(t, roleFile, strings.Replace(testkit.Read(t, roleFile), "---\n", "---\nmodel: haiku\n", 1))
	letter := filepath.Join(t.TempDir(), "letter.md")
	testkit.Write(t, letter, "Review it.\n")
	calls()
	second := filepath.Join(v.Inbox("surveyor"), "002-admiral.md")
	says(t, "Letter 2: "+second+"\nThe surveyor is started.\n", worktree, "send", "surveyor", letter)
	if got := testkit.Read(t, second); got != "Review it.\n" || !testkit.Exists(letter) {
		t.Errorf("the letter: %q, and the file it was read from stays: %v", got, testkit.Exists(letter))
	}
	if got := calls(); !strings.Contains(got, "--bg -n group/one surveyor --model haiku --tools Read,Bash,Grep,Glob -- You are the surveyor of the Armada voyage \"group/one\". "+
		"Run `armada guide surveyor` and follow it. You have a letter: run `armada inbox`.\n") {
		t.Errorf("calls: %s", got)
	}
	if v = one(); v.Agents["surveyor"].SessionID != "bbbbbbbb-full" || v.Agents["surveyor"].Told != 2 || v.Agents["surveyor"].ToldAt.IsZero() {
		t.Errorf("the surveyor: %+v", v.Agents["surveyor"])
	}
	if out, _ := armada(t, dir, "status"); !regexp.MustCompile(`surveyor      ● working  \d+s  ✉ 1`).MatchString(out) {
		t.Errorf("status: %s", out)
	}

	// One that works is knocked on, and not stopped. So is one that is
	// idle, and the admiral.
	for _, state := range []string{busy, done, asking} {
		fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+state)
		calls()
		if got := write(t, worktree, "surveyor"); got != "The surveyor is told.\n" {
			t.Errorf("a letter to one that is %s: %q", state, got)
		}
		if got := calls(); !strings.Contains(got, knock("bbbbbbbb")) || strings.Contains(got, "--bg") || strings.Contains(got, "rm ") {
			t.Errorf("calls for one that is %s: %s", state, got)
		}
	}
	by(t, "bbbbbbbb")
	// Letters are printed whole, the oldest first. When one cannot be read
	// none is marked read.
	fifth := filepath.Join(v.Inbox("surveyor"), "005-admiral.md")
	testkit.Write(t, fifth, "# Two things\n\n- one\n- two\n")
	if err := os.Chmod(fifth, 0); err != nil {
		t.Fatal(err)
	}
	refused(t, "letter 5: open "+fifth, worktree, "inbox")
	if err := os.Chmod(fifth, 0o644); err != nil {
		t.Fatal(err)
	}
	says(t, "4 unread letters:\n\n"+inboxed(t, second, "")+
		inboxed(t, filepath.Join(v.Inbox("surveyor"), "003-admiral.md"), "")+
		inboxed(t, filepath.Join(v.Inbox("surveyor"), "004-admiral.md"), "")+
		"--- Letter 5 from admiral: "+fifth+"\n\n# Two things\n\n- one\n- two\n\n", worktree, "inbox")
	stdin = "Pass.\n"
	sixth := filepath.Join(v.Inbox("admiral"), "006-surveyor.md")
	calls()
	says(t, "Letter 6: "+sixth+"\nThe admiral is told.\n", worktree, "send", "admiral", "-")
	if got := calls(); !strings.Contains(got, knock("aaaaaaaa")) {
		t.Errorf("calls: %s", got)
	}
	if got := testkit.Read(t, sixth); got != "Pass.\n" {
		t.Errorf("the letter from stdin: %q", got)
	}

	// One that is gone is continued in the same conversation, also when
	// Claude Code still lists it.
	for _, state := range []string{stopped, ended} {
		fakeclaude.SetSessions(t, "bbbbbbbb "+state)
		calls()
		if got := write(t, worktree, "surveyor"); got != "The surveyor is brought back and told.\n" {
			t.Errorf("a letter to one that is gone: %q", got)
		}
		if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n--bg --resume bbbbbbbb-full --model haiku --tools Read,Bash,Grep,Glob -- "+knockPrompt+"\n") {
			t.Errorf("calls: %s", got)
		}
	}

	// Stop: one that does not run is left alone.
	fakeclaude.SetSessions(t, "bbbbbbbb "+busy, "dddddddd "+stopped, "eeeeeeee "+ended)
	v = one()
	v.Agents["shipwright"] = voyage.Agent{SessionID: "dddddddd-full"}
	v.Agents["tester"] = voyage.Agent{SessionID: "eeeeeeee-full"}
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	calls()
	says(t, "surveyor: stopped\nshipwright: not running\ntester: not running\n", worktree, "stop", "surveyor", "shipwright", "tester")
	if got := calls(); !strings.Contains(got, "stop bbbbbbbb\n") || strings.Count(got, "stop ") != 1 {
		t.Errorf("calls: %s", got)
	}
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "shipwright    ■ stopped") {
		t.Errorf("status: %s", out)
	}
	// A name that is no agent of the voyage stops nobody, and nor do the others
	// beside it.
	for name, want := range map[string]string{
		"admiral":    "the admiral is the user's session",
		"governor":   "the governor is no agent of a voyage: `armada governor --pause` stops its session",
		"nosuch":     `voyage group/one has no agent "nosuch": it has surveyor, shipwright, tester`,
		"mutineer":   `voyage group/one has no agent "mutineer"`,
		"../../evil": "invalid role name",
	} {
		refused(t, want, worktree, "stop", "surveyor", name)
	}
	if got := calls(); strings.Contains(got, "stop ") {
		t.Errorf("calls: %s", got)
	}
	if testkit.Exists(filepath.Join(v.Folder, "locks", "agent-nosuch")) {
		t.Error("a lock for nobody")
	}

	// A session that does not start leaves the letter in the inbox, and the
	// tree shows that it waits.
	t.Setenv(fakeclaude.IDEnv, "")
	stdin = "Challenge it."
	refused(t, "the letter is in the inbox, but the mutineer did not start: claude --bg", worktree, "send", "mutineer", "-")
	if v = one(); v.Agents["mutineer"].SessionID != "" || v.Agents["mutineer"].Told != 0 || len(v.Unread("mutineer")) != 1 {
		t.Errorf("voyage: %+v", v)
	}
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "mutineer      ○ not started  ✉ 1") {
		t.Errorf("status: %s", out)
	}
	refused(t, "its admiral did not start", dir, "new", "two", "--base", "main")
}

// What a letter cannot be, and who can send one.
func TestSendRefuses(t *testing.T) {
	dir, worktree := started(t, "one")
	fakegh.Install(t, "[]")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	send := func(want, dir string, args ...string) {
		t.Helper()
		stdin = "Hello."
		refused(t, want, dir, append([]string{"send"}, args...)...)
	}
	send("name the voyage with --voyage", dir, "surveyor", "-")
	send(`no voyage "nine"`, dir, "surveyor", "-", "--voyage", "nine")
	send(`no role "captain"`, worktree, "captain", "-")
	send("invalid role name", worktree, "../surveyor", "-")
	send("the letter: open missing.md", worktree, "surveyor", "missing.md")
	// A role that is turned off gets no letter, and the error says how to
	// turn it on.
	surveyor := filepath.Join(dir, ".armada", "roles", "surveyor.md")
	kept := testkit.Read(t, surveyor)
	testkit.Write(t, surveyor, strings.Replace(kept, "enabled: true", "enabled: false", 1))
	send(`role "surveyor" is turned off: "enabled: true" in .armada/roles/surveyor.md turns it on`, worktree, "surveyor", "-")
	testkit.Write(t, surveyor, kept)
	stdin = " \n"
	refused(t, "the letter is empty", worktree, "send", "surveyor", "-")
	// An agent of another voyage is nobody here, and nobody Armada knows
	// is nobody anywhere.
	must(t, dir, "new", "two", "--base", "main")
	for _, id := range []string{"bbbbbbbb", "cccccccc"} {
		by(t, id)
		send("cannot tell who writes", worktree, "surveyor", "-")
	}
	if v := find(t, dir, "one"); len(v.Letters) != 0 {
		t.Errorf("letters: %+v", v.Letters)
	}
	// Nothing is sent in a voyage that is paused.
	must(t, dir, "pause", "one")
	send("voyage one is paused: `armada resume one` opens it again", dir, "admiral", "-", "--voyage", "one")
}

// When Claude Code does not take the prompt, an idle role is stopped and
// continued with it. Everyone else is left alone, and the letter waits.
func TestKnockFails(t *testing.T) {
	dir, worktree := started(t, "one")
	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	write(t, worktree, "surveyor")
	t.Setenv(fakeclaude.KnockEnv, "refused")
	told := func(name string) int { return find(t, dir, "one").Agents[name].Told }

	const waits = " could not be told, and the letter waits until it looks in its inbox (claude --resume "
	if got := write(t, worktree, "surveyor"); !strings.HasPrefix(got, "The surveyor"+waits+"bbbbbbbb: ") || told("surveyor") != 1 {
		t.Errorf("one that works: %q, told of %d", got, told("surveyor"))
	}
	if got := write(t, worktree, "admiral"); !strings.HasPrefix(got, "The admiral"+waits+"aaaaaaaa: ") || told("admiral") != 0 {
		t.Errorf("the admiral: %q, told of %d", got, told("admiral"))
	}
	if got := calls(); strings.Contains(got, "rm ") {
		t.Errorf("stopped one: %s", got)
	}

	// Within the grace an idle one may be about to start on the last one.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	voyage.Grace = time.Hour
	t.Cleanup(func() { voyage.Grace = 0 })
	if got := write(t, worktree, "surveyor"); !strings.HasPrefix(got, "The surveyor"+waits) {
		t.Errorf("one just told: %q", got)
	}
	voyage.Grace = 0
	if got := write(t, worktree, "surveyor"); got != "The surveyor is stopped, continued and told.\n" || told("surveyor") != 5 {
		t.Errorf("one that is idle: %q, told of %d", got, told("surveyor"))
	}
	if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n--bg --resume bbbbbbbb-full ") {
		t.Errorf("calls: %s", got)
	}

	// One that waits for the user is not knocked on, and hears nothing.
	fakeclaude.SetSessions(t, "aaaaaaaa "+waiting, "bbbbbbbb "+waiting)
	calls()
	for _, to := range []string{"admiral", "surveyor"} {
		if got := write(t, worktree, to); got != "The "+to+" waits for the user: the letter waits too.\n" {
			t.Errorf("one on a prompt: %q", got)
		}
	}
	// An admiral that is gone is the user's to bring back.
	fakeclaude.SetSessions(t)
	if got := write(t, worktree, "admiral"); got != "The admiral does not run: the letter waits.\n" {
		t.Errorf("an admiral that is gone: %q", got)
	}
	if got := calls(); strings.Contains(got, "--resume") {
		t.Errorf("calls: %s", got)
	}

	// Nobody is told twice of the same letter, nor of one it has read.
	v := find(t, dir, "one")
	if err := v.MarkRead("surveyor", v.Newest("surveyor")); err != nil {
		t.Fatal(err)
	}
	if did, err := reach(dir, &v, "surveyor"); err != nil || did.said != "knows of it already" {
		t.Errorf("one that has read it: %+v, %v", did, err)
	}
}

// An admiral or a governor left up over an update of Claude Code is not
// knocked on: an idle one is restarted, and then told.
func TestKnockOnAnOlderBuild(t *testing.T) {
	dir, worktree := started(t, "one")
	if err := (governor.Governor{SessionID: "99999999-full"}).Save(dir); err != nil {
		t.Fatal(err)
	}
	told := func(name string) int { return find(t, dir, "one").Agents[name].Told }
	t.Setenv(fakeclaude.KnockEnv, "other build")
	sessions := map[string]string{"admiral": "aaaaaaaa", "governor": "99999999"}
	for to, id := range sessions {
		calls := fakeclaude.Install(t)

		// In a turn, or with a command running, it is left alone.
		fakeclaude.SetSessions(t, id+" "+busy)
		before := told(to)
		if got := write(t, worktree, to); got != "The "+to+" runs an older Claude Code and could not be told: the letter waits until it looks in its inbox or is restarted.\n" || told(to) != before {
			t.Errorf("the %s at work: %q, told of %d", to, got, told(to))
		}
		if got := calls(); strings.Contains(got, "respawn") {
			t.Errorf("calls: %s", got)
		}

		fakeclaude.SetSessions(t, id+" "+done)
		if got := write(t, worktree, to); got != "The "+to+" ran an older Claude Code, and is restarted and told.\n" || told(to) != find(t, dir, "one").Newest(to) {
			t.Errorf("the %s, idle: %q, told of %d", to, got, told(to))
		}
		if got := strings.ReplaceAll(calls(), "agents --json --all\n", ""); got != knock(id)+"respawn "+id+"\n"+knock(id) {
			t.Errorf("calls: %s", got)
		}
	}

	// A restart is tried once, and one that does not help is said.
	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	before := told("admiral")
	t.Setenv(fakeclaude.KnockEnv, "other build still")
	if got := write(t, worktree, "admiral"); !strings.HasPrefix(got, "The admiral ran an older Claude Code and was restarted, but could not be told, and the letter waits until it looks in its inbox (claude --resume aaaaaaaa: ") {
		t.Errorf("one that is refused again: %q", got)
	}
	if got := calls(); strings.Count(got, "respawn") != 1 {
		t.Errorf("calls: %s", got)
	}
	t.Setenv(fakeclaude.FailEnv, "respawn")
	if got := write(t, worktree, "admiral"); !strings.HasPrefix(got, "The admiral runs an older Claude Code and could not be restarted: the letter waits until it looks in its inbox or is restarted (claude respawn aaaaaaaa: ") {
		t.Errorf("one that is not restarted: %q", got)
	}
	t.Setenv(fakeclaude.FailEnv, "")
	if told("admiral") != before {
		t.Errorf("told of %d", told("admiral"))
	}

	// Nothing else that goes wrong with a knock restarts anyone.
	t.Setenv(fakeclaude.KnockEnv, "silent")
	was := claude.KnockWait
	claude.KnockWait = 200 * time.Millisecond
	t.Cleanup(func() { claude.KnockWait = was })
	calls()
	if got := write(t, worktree, "admiral"); !strings.Contains(got, "it did not say that the prompt was sent") {
		t.Errorf("a silent one: %q", got)
	}
	// And a role is stopped and continued, as after any failed knock.
	t.Setenv(fakeclaude.KnockEnv, "other build")
	if err := new(find(t, dir, "one")).Change(func(v *voyage.Voyage) { v.Agents["surveyor"] = voyage.Agent{SessionID: "bbbbbbbb-full"} }); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	if got := write(t, worktree, "surveyor"); got != "The surveyor is stopped, continued and told.\n" {
		t.Errorf("a role: %q", got)
	}
	if got := calls(); strings.Contains(got, "respawn") {
		t.Errorf("calls: %s", got)
	}
}

// One that was restarted is knocked on once it is listed as running, and not
// at all when it never is: the knock would become the session.
func TestKnockAfterARestart(t *testing.T) {
	_, worktree := started(t, "one")
	t.Setenv(fakeclaude.KnockEnv, "other build")
	t.Cleanup(func() { voyage.Grace = 0 })

	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.AwayEnv, "1000000")
	voyage.Grace = 50 * time.Millisecond
	if got := write(t, worktree, "admiral"); got != "The admiral ran an older Claude Code and was restarted, but could not be told, and the letter waits until it looks in its inbox (its session does not run).\n" {
		t.Errorf("one that does not come back: %q", got)
	}
	if got := strings.ReplaceAll(calls(), "agents --json --all\n", ""); got != knock("aaaaaaaa")+"respawn aaaaaaaa\n" {
		t.Errorf("calls: %s", got)
	}

	calls = fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.AwayEnv, "3")
	voyage.Grace = time.Hour
	if got := write(t, worktree, "admiral"); got != "The admiral ran an older Claude Code, and is restarted and told.\n" {
		t.Errorf("one that takes a while: %q", got)
	}
	if got := calls(); !strings.HasSuffix(got, "respawn aaaaaaaa\n"+strings.Repeat("agents --json --all\n", 4)+knock("aaaaaaaa")) {
		t.Errorf("calls: %s", got)
	}
}

// Two voyages that write to the governor at once restart it once: the second
// waits, and finds it on the build that is installed. A second restart would cut
// off the turn that the first letter started.
func TestTwoVoyagesTellTheGovernor(t *testing.T) {
	dir, _ := started(t, "one")
	must(t, dir, "new", "two", "--base", "main")
	if err := (governor.Governor{SessionID: "99999999-full"}).Save(dir); err != nil {
		t.Fatal(err)
	}
	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "99999999 "+done)
	t.Setenv(fakeclaude.KnockEnv, "other build")
	said := make(chan string, 2)
	for _, name := range []string{"one", "two"} {
		v := find(t, dir, name)
		if _, err := v.Post("governor", "admiral", []byte("Which ticket?")); err != nil {
			t.Fatal(err)
		}
		go func() {
			did, err := reach(dir, &v, "governor")
			if err != nil {
				t.Error(err)
			}
			said <- did.said
		}()
	}
	if did := []string{<-said, <-said}; !slices.Contains(did, "ran an older Claude Code, and is restarted and told") || !slices.Contains(did, "is told") {
		t.Errorf("two at once: %q", did)
	}
	if got := calls(); strings.Count(got, "respawn") != 1 {
		t.Errorf("calls: %s", got)
	}
}

// Letters go between a governor and an admiral, and are kept in the voyage
// they are about.
func TestGovernorsLetters(t *testing.T) {
	dir, worktree := started(t, "one")
	calls := fakeclaude.Install(t)
	status := func() string { return ansi.Strip(must(t, dir, "status")) }

	// A letter to a governor that never started waits for it.
	by(t, "aaaaaaaa")
	stdin = "Which ticket?"
	inbox := find(t, dir, "one").Inbox("governor")
	first := filepath.Join(inbox, "001-admiral.md")
	says(t, "Letter 1: "+first+"\nThe governor does not run: the letter waits.\n", worktree, "send", "governor", "-")
	if got := status(); !strings.HasPrefix(got, "governor         ○ not started  ✉ 1\n") {
		t.Errorf("status: %s", got)
	}

	// One that runs is knocked on, in the main checkout.
	if err := (governor.Governor{SessionID: "99999999-full"}).Save(dir); err != nil {
		t.Fatal(err)
	}
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "99999999 "+done)
	calls()
	stdin = "And which base?"
	if out := must(t, worktree, "send", "governor", "-"); !strings.HasSuffix(out, "\nThe governor is told.\n") {
		t.Errorf("send: %q", out)
	}
	if got := calls(); !strings.Contains(got, knock("99999999")) {
		t.Errorf("calls: %s", got)
	}
	if v := find(t, dir, "one"); v.Agents["governor"].SessionID != "" || v.Agents["governor"].Told != 2 || len(v.Roles()) != 1 {
		t.Errorf("voyage: %+v", v)
	}

	// The user in a shell can look, and marks nothing.
	by(t, "")
	list := "--- Letter 1 from admiral, voyage one: " + first + "\n\nWhich ticket?\n\n" + inboxed(t, filepath.Join(inbox, "002-admiral.md"), ", voyage one")
	says(t, "2 unread letters:\n\n"+list+"These are the governor's, and stay unread until its own session runs this.\n", dir, "inbox")
	refused(t, "cannot tell who asks", worktree, "inbox")

	// The governor reads those of every voyage, and they are read.
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "99999999 "+done, "cccccccc "+done)
	by(t, "99999999")
	must(t, dir, "new", "two", "--base", "main", "--", "From the ticket.")
	two := find(t, dir, "two")
	if got := testkit.Read(t, filepath.Join(two.Inbox("admiral"), "001-governor.md")); got != "From the ticket.\n" {
		t.Errorf("the first letter of a voyage the governor started: %q", got)
	}
	if _, err := two.Post("governor", "admiral", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if got := status(); !strings.HasPrefix(got, "governor         ○ idle  ✉ 3\n") {
		t.Errorf("status: %s", got)
	}
	says(t, "3 unread letters:\n\n"+list+inboxed(t, filepath.Join(two.Inbox("governor"), "002-admiral.md"), ", voyage two"), dir, "inbox")
	says(t, "No unread letters.\n", dir, "inbox")
	if got := status(); !strings.HasPrefix(got, "governor         ○ idle\n") {
		t.Errorf("status: %s", got)
	}

	// It writes to an admiral from the main checkout, and names the voyage.
	stdin = "1234."
	if out := must(t, dir, "send", "--voyage", "one", "admiral", "-"); !strings.HasSuffix(out, "003-governor.md\nThe admiral is told.\n") {
		t.Errorf("send: %q", out)
	}

	// An admiral reads its own inbox wherever it stands.
	by(t, "aaaaaaaa")
	says(t, "1 unread letter:\n\n"+inboxed(t, filepath.Join(find(t, dir, "one").Inbox("admiral"), "003-governor.md"), ""), dir, "inbox")

	// A governor's record that does not read is said.
	testkit.Write(t, governor.File(dir), "not json")
	refused(t, "governor.json", dir, "inbox")
	refused(t, "governor.json", worktree, "wait")
	stdin = "x"
	refused(t, "governor.json", worktree, "send", "admiral", "-")
	stdin = "x"
	refused(t, "governor.json", worktree, "send", "governor", "-")
}

func TestWait(t *testing.T) {
	dir, worktree := started(t, "one")
	calls := fakeclaude.Install(t)
	one := func() voyage.Voyage { return find(t, dir, "one") }
	// Whatever the reason it returns for, that is no error: the first line
	// says which it is.
	returns := func(why, want string) {
		t.Helper()
		says(t, why+"\n"+want+"\n", worktree, "wait")
	}

	// Only an agent of a voyage has others to wait for.
	refused(t, "only an agent of a voyage can wait", worktree, "wait")
	by(t, "aaaaaaaa")
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy)
	returns(whyNobody, "Nobody owes a letter.")

	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+busy)
	write(t, worktree, "surveyor")

	// One on a prompt ends the wait; one that is done or gone does when
	// nobody else is at work, and is named when it owes a letter. The one who
	// waits is busy all the while, and does not count.
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+waiting)
	returns(whyPrompt, "surveyor: waits on a permission prompt\nThen wait again, past that prompt: `armada wait --past surveyor`")
	calls()
	for _, state := range []string{done, asking, ended, stopped} {
		fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+state)
		returns(whyNobody, "These owe a letter: surveyor")
	}
	// It has been told of its letter, so it is not told again.
	if got := calls(); strings.Contains(got, "--resume") {
		t.Errorf("calls: %s", got)
	}

	// A letter ends the wait, before a prompt does, and stays unread.
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+busy)
	go func() {
		time.Sleep(50 * time.Millisecond)
		v := one()
		if _, err := v.Post("admiral", "surveyor", []byte("A question.")); err != nil {
			t.Error(err)
		}
	}()
	letter := filepath.Join(one().Inbox("admiral"), "002-surveyor.md")
	returns(whyLetter, "surveyor (still at work): "+letter)
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+waiting)
	returns(whyLetter, "surveyor (not at work): "+letter)
	stdin = "Hurry."
	by(t, "")
	must(t, worktree, "send", "admiral", "-")
	by(t, "aaaaaaaa")
	returns(whyLetter, "surveyor (not at work): "+letter+"\nuser: "+filepath.Join(one().Inbox("admiral"), "003-user.md"))
	must(t, worktree, "inbox")

	// A role that has not been told of its letter, or has no agent, is told
	// nothing: it owes a letter, and the admiral sees to it.
	v := one()
	for _, to := range []string{"surveyor", "mutineer"} {
		if _, err := v.Post(to, "admiral", []byte("More.")); err != nil {
			t.Fatal(err)
		}
	}
	for _, state := range []string{done, stopped} {
		fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+state)
		calls()
		returns(whyNobody, "These owe a letter: surveyor, mutineer")
		if got := strings.ReplaceAll(calls(), "agents --json --all\n", ""); got != "" {
			t.Errorf("calls for one that is %s: %s", state, got)
		}
	}
}

// A wait past a prompt goes on while that prompt stands, and ends on
// whatever else comes.
func TestWaitPast(t *testing.T) {
	dir, worktree := started(t, "one")
	fakeclaude.Install(t)
	v := find(t, dir, "one")
	if err := v.Change(func(v *voyage.Voyage) {
		v.Agents["surveyor"] = voyage.Agent{SessionID: "bbbbbbbb-full"}
		v.Agents["mutineer"] = voyage.Agent{SessionID: "cccccccc-full"}
	}); err != nil {
		t.Fatal(err)
	}
	by(t, "aaaaaaaa")
	const again = "\nThen wait again, past that prompt: `armada wait --past "

	refused(t, "requires at least 1 arg", worktree, "wait", "--past")
	refused(t, "unknown command", worktree, "wait", "surveyor")
	for _, name := range []string{"admiral", "nosuch"} {
		refused(t, `has no agent "`+name+`" to wait past: it has mutineer, surveyor`, worktree, "wait", "--past", name)
	}

	// ends runs the wait with the surveyor on a prompt, checks that it is
	// still waiting after many looks, and then has something happen.
	ends := func(want string, then func()) {
		t.Helper()
		fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+waiting, "cccccccc "+done)
		var happened atomic.Bool
		go func() {
			time.Sleep(200 * time.Millisecond)
			happened.Store(true)
			then()
		}()
		says(t, want+"\n", worktree, "wait", "--past", "surveyor")
		if !happened.Load() {
			t.Error("it ended while only the prompt it was to wait past stood")
		}
	}
	// Another agent's prompt, and the next wait goes past both.
	ends(whyPrompt+"\nmutineer: waits on a permission prompt"+again+"surveyor mutineer`", func() {
		fakeclaude.ChangeSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+waiting, "cccccccc "+waiting)
	})
	// Off the prompt, with nobody at work.
	ends(whyNobody+"\nNobody owes a letter.", func() {
		fakeclaude.ChangeSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+done, "cccccccc "+done)
	})
	// Off the prompt, and then on the next one.
	ends(whyPrompt+"\nsurveyor: waits on a permission prompt"+again+"surveyor`", func() {
		fakeclaude.ChangeSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+busy, "cccccccc "+done)
		time.Sleep(500 * time.Millisecond)
		fakeclaude.ChangeSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+waiting, "cccccccc "+done)
	})
	// A letter.
	ends(whyLetter+"\nmutineer (not at work): "+filepath.Join(v.Inbox("admiral"), "001-mutineer.md"), func() {
		if _, err := v.Post("admiral", "mutineer", []byte("A question.")); err != nil {
			t.Error(err)
		}
	})
}

// An agent that was just told of a letter counts as at work, though its
// session does not show it yet.
func TestGrace(t *testing.T) {
	dir, worktree := started(t, "one")
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	voyage.Grace = time.Hour
	t.Cleanup(func() { voyage.Grace = 0 })
	write(t, worktree, "surveyor")
	v := find(t, dir, "one")
	sessions, err := claude.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if !v.AtWork("surveyor", sessions) || !v.AtWork("surveyor", nil) || v.AtWork("admiral", sessions) {
		t.Error("the grace after a letter")
	}

	// One that is coming back is waited for, and not brought back twice.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	go func() {
		time.Sleep(100 * time.Millisecond)
		fakeclaude.ChangeSessions(t, "bbbbbbbb "+busy)
	}()
	if got := write(t, worktree, "surveyor"); got != "The surveyor is told.\n" {
		t.Errorf("one that is coming back: %q", got)
	}
}

// A command that stops or restarts an agent waits for one that is bringing
// it back, and then goes by what the agent is by then.
func TestOneCommandAtATime(t *testing.T) {
	dir, worktree := started(t, "one")
	fakegh.Install(t, "[]")
	calls := fakeclaude.Install(t)
	v := find(t, dir, "one")
	if _, err := v.Post("surveyor", "admiral", []byte("Review it.")); err != nil {
		t.Fatal(err)
	}
	// meanwhile has another command hold the surveyor, which is not listed
	// yet, and then starts its session and lets go.
	meanwhile := func() {
		t.Helper()
		fakeclaude.SetSessions(t, "aaaaaaaa "+done)
		calls()
		other := find(t, dir, "one")
		unlock, err := other.LockAgent("surveyor")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			defer unlock()
			time.Sleep(100 * time.Millisecond)
			fakeclaude.ChangeSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
			if err := other.Change(func(v *voyage.Voyage) { v.Agents["surveyor"] = voyage.Agent{SessionID: "bbbbbbbb-full"} }); err != nil {
				t.Error(err)
			}
		}()
	}
	meanwhile()
	says(t, "surveyor: stopped\n", worktree, "stop", "surveyor")
	meanwhile()
	says(t, "Voyage one: nothing to restart\n", dir, "resume", "one")
	if got := calls(); strings.Contains(got, "rm ") || strings.Contains(got, "--resume") {
		t.Errorf("resume calls: %s", got)
	}
	// One that is started for the first time while its voyage is paused goes too.
	if err := v.Change(func(v *voyage.Voyage) { delete(v.Agents, "surveyor") }); err != nil {
		t.Fatal(err)
	}
	meanwhile()
	must(t, dir, "pause", "one")
	if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n") {
		t.Errorf("pause calls: %s", got)
	}
}

// A letter that was filed just before its voyage was paused starts and
// tells nobody in it.
func TestReachInPausedVoyage(t *testing.T) {
	dir, _ := started(t, "one")
	if err := (governor.Governor{SessionID: "99999999-full"}).Save(dir); err != nil {
		t.Fatal(err)
	}
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "99999999 "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	stale := find(t, dir, "one")
	for _, to := range []string{"surveyor", "admiral", "governor"} {
		if _, err := stale.Post(to, "user", []byte("Hello.")); err != nil {
			t.Fatal(err)
		}
	}
	other := stale
	if err := other.Change(func(v *voyage.Voyage) { v.State = voyage.Paused }); err != nil {
		t.Fatal(err)
	}
	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "99999999 "+done)
	for _, to := range []string{"surveyor", "admiral"} {
		before := stale
		if did, err := reach(dir, &before, to); err != nil || did.anew || did.said != "is not told, as the voyage is paused: the letter waits" {
			t.Errorf("the %s: %+v, %v", to, did, err)
		}
	}
	if got := calls(); got != "" {
		t.Errorf("calls: %s", got)
	}
	if did, err := reach(dir, &stale, "governor"); err != nil || did.said != "is told" {
		t.Errorf("the governor: %+v, %v", did, err)
	}
}

// An agent's first command can come before Armada has recorded its session:
// it is looked for a little longer.
func TestAskerWaits(t *testing.T) {
	dir, worktree := started(t, "one")
	askerWait = 5 * time.Second
	t.Cleanup(func() { askerWait = 0 })
	by(t, "bbbbbbbb")
	go func() {
		time.Sleep(50 * time.Millisecond)
		v := find(t, dir, "one")
		if err := v.Change(func(v *voyage.Voyage) { v.Agents["surveyor"] = voyage.Agent{SessionID: "bbbbbbbb-full"} }); err != nil {
			t.Error(err)
		}
	}()
	says(t, "No unread letters.\n", worktree, "inbox")
}

func TestSendAndRenameWhenRexFails(t *testing.T) {
	dir, worktree := started(t, "one")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy, "cccccccc "+busy)
	fakerex.Install(t)
	fakerex.SetWindows(t, "")
	stderr := errOutput(t)

	// In Rex the agent starts all the same, and Armada says its pane did
	// not open.
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	if got := write(t, worktree, "surveyor"); got != "The surveyor is started.\n" {
		t.Errorf("send: %q", got)
	}
	if got := stderr.String(); !strings.HasPrefix(got, "the agent runs, but its pane did not open") {
		t.Errorf("send said: %q", got)
	}
	if v := find(t, dir, "one"); v.Agents["surveyor"].SessionID != "bbbbbbbb-full" {
		t.Errorf("voyage: %+v", v)
	}
	// The same for a rename and the panes' labels.
	stderr.Reset()
	says(t, "Voyage two: branch two\n", worktree, "rename", "two")
	if got := stderr.String(); !strings.HasPrefix(got, "The voyage is renamed, but not all of its panes are: ") {
		t.Errorf("rename said: %q", got)
	}

	// Outside Rex nothing is said.
	t.Setenv("REX_BLOCK", "")
	stderr.Reset()
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "cccccccc "+busy)
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	write(t, worktree, "mutineer")
	must(t, worktree, "rename", "three")
	if got := stderr.String(); got != "" {
		t.Errorf("said outside Rex: %q", got)
	}
}

// A letter that is filed, and whose reader is about to be told of it, keeps the
// wait going: the send that filed it may be starting the reader right now.
func TestWaitForALetterOnItsWay(t *testing.T) {
	dir, worktree := started(t, "one")
	voyage.Grace = time.Second
	t.Cleanup(func() { voyage.Grace = 0 })
	by(t, "aaaaaaaa")
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy)
	v := find(t, dir, "one")
	if _, err := v.Post("surveyor", "admiral", []byte("Review it.")); err != nil {
		t.Fatal(err)
	}
	begun := time.Now()
	says(t, whyNobody+"\nThese owe a letter: surveyor\n", worktree, "wait")
	if took := time.Since(begun); took < voyage.Grace/2 {
		t.Errorf("the wait ended after %s", took)
	}
}

// A role that was stopped is brought back at once, however lately it was told
// of a letter: it is not about to start on that one any more.
func TestSendAfterStop(t *testing.T) {
	_, worktree := started(t, "one")
	voyage.Grace = 5 * time.Second
	t.Cleanup(func() { voyage.Grace = 0 })
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	write(t, worktree, "surveyor")
	says(t, "surveyor: stopped\n", worktree, "stop", "surveyor")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+stopped)
	begun := time.Now()
	stdin = "Read this now."
	if out := must(t, worktree, "send", "surveyor", "-"); !strings.Contains(out, "is brought back and told") {
		t.Errorf("send: %q", out)
	}
	if took := time.Since(begun); took > voyage.Grace/2 {
		t.Errorf("the send took %s", took)
	}
}

// Stopping an agent writes one thing: that it was told of a letter a moment
// ago is forgotten. Otherwise it leaves the record alone.
func TestStopWritesNothing(t *testing.T) {
	dir, worktree := started(t, "one")
	v := find(t, dir, "one")
	if err := v.Change(func(v *voyage.Voyage) { v.Agents["surveyor"] = voyage.Agent{SessionID: "bbbbbbbb-full"} }); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(v.Folder, "voyage.json"), old, old); err != nil {
		t.Fatal(err)
	}
	says(t, "surveyor: not running\n", worktree, "stop", "surveyor")
	if v, err := voyage.Find(dir, "one"); err != nil || time.Since(v.Active) < 47*time.Hour {
		t.Errorf("the record was written: %v, %v", v.Active, err)
	}
}

func TestWhenClaudeFails(t *testing.T) {
	dir, worktree := started(t, "one")
	fakegh.Install(t, "[]")
	fakerex.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	write(t, worktree, "surveyor")
	one := func() voyage.Voyage { return find(t, dir, "one") }
	by(t, "aaaaaaaa")

	// A stop that fails is an error; the other roles are still seen to.
	t.Setenv(fakeclaude.FailEnv, "stop")
	v := one()
	if err := v.Change(func(v *voyage.Voyage) { v.Agents["shipwright"] = voyage.Agent{SessionID: "dddddddd-full"} }); err != nil {
		t.Fatal(err)
	}
	out, err := armada(t, worktree, "stop", "surveyor", "shipwright")
	if err == nil || !strings.Contains(err.Error(), "claude stop bbbbbbbb: fake claude: stop failed") || out != "shipwright: not running\n" {
		t.Errorf("stop: %q, %v", out, err)
	}

	// Sessions that cannot be listed stop every command that needs them,
	// before it changes anything. A letter is filed by then.
	t.Setenv(fakeclaude.FailEnv, "agents")
	for _, c := range []struct {
		dir  string
		args []string
	}{
		{dir, []string{"status"}},
		{dir, []string{"pause", "one"}},
		{dir, []string{"resume", "one"}},
		{worktree, []string{"stop", "surveyor"}},
		{worktree, []string{"wait"}},
		{worktree, []string{"send", "surveyor", "-"}},
	} {
		stdin = "More."
		refused(t, "claude agents", c.dir, c.args...)
	}
	by(t, "") // an agent opens nothing
	refused(t, "claude agents", dir, "open", "one")
	by(t, "aaaaaaaa")
	if v := one(); v.State != voyage.Open || len(v.Letters) != 2 || v.Agents["surveyor"].Told != 1 {
		t.Errorf("voyage: %+v", v)
	}

	// A session that cannot be removed cannot be continued: the letter
	// waits.
	t.Setenv(fakeclaude.FailEnv, "rm")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+ended)
	stdin = "Now."
	refused(t, "the letter is in the inbox, but the surveyor could not be told: claude rm bbbbbbbb", worktree, "send", "surveyor", "-")
	if v := one(); len(v.Letters) != 3 || v.Agents["surveyor"].Told != 1 {
		t.Errorf("voyage: %+v", v)
	}

	// Pause: an agent's session that cannot be removed stops it, and the
	// voyage stays open.
	if _, err := armada(t, dir, "pause", "one"); err == nil || one().State != voyage.Open {
		t.Errorf("pause: %v, paused %v", err, one().State != voyage.Open)
	}
	// The admiral's goes last, after the pause is recorded.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	if _, err := armada(t, dir, "pause", "one"); err == nil || one().State == voyage.Open {
		t.Errorf("pause with only the admiral left: %v, paused %v", err, one().State != voyage.Open)
	}
}

// A voyage with only an admiral has no other agent whose end would fail
// first: it stays open, and keeps its worktree, all the same.
func TestPauseWhenSessionsCannotBeListed(t *testing.T) {
	dir, worktree := started(t, "one")
	fakegh.Install(t, "[]")
	fakerex.Install(t)
	t.Setenv(fakeclaude.FailEnv, "agents")
	refused(t, "claude agents", dir, "pause", "one")
	if find(t, dir, "one").State != voyage.Open || !testkit.Exists(worktree) {
		t.Error("the voyage is paused, or its worktree is gone")
	}
	t.Setenv(fakeclaude.FailEnv, "")
	must(t, dir, "pause", "one")
	if find(t, dir, "one").State == voyage.Open {
		t.Error("the voyage is still open")
	}
}

// What another command records while an agent starts stays: here a letter it
// was sent meanwhile, and the pull request.
func TestReachKeepsWhatOthersWrite(t *testing.T) {
	dir, _ := started(t, "one")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	stale := find(t, dir, "one")
	if _, err := stale.Post("surveyor", "admiral", []byte("Review it.")); err != nil {
		t.Fatal(err)
	}
	other := stale
	if _, err := other.Post("admiral", "shipwright", []byte("Done.")); err != nil {
		t.Fatal(err)
	}
	if err := other.Change(func(v *voyage.Voyage) { v.PR = 7 }); err != nil {
		t.Fatal(err)
	}
	if _, err := reach(dir, &stale, "surveyor"); err != nil {
		t.Fatal(err)
	}
	if v := find(t, dir, "one"); v.PR != 7 || len(v.Letters) != 2 || v.Agents["surveyor"].SessionID != "bbbbbbbb-full" || v.Agents["surveyor"].Told != 1 {
		t.Errorf("voyage: %+v", v)
	}
}

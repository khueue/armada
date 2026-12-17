package cmd

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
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
	m := one()
	if m.Branch != "group/one" || m.Base != "main" || m.Agents["admiral"].SessionID != "aaaaaaaa-full" || m.Agents["admiral"].Told != 1 {
		t.Errorf("voyage: %+v", m)
	}
	if got := calls(); !strings.Contains(got, "--bg -n group/one -- You are the admiral") || !strings.Contains(got, "Its folder is "+m.Folder) ||
		!strings.Contains(got, "You have a letter in your inbox, "+m.Inbox("admiral")+": run `armada inbox`.") || strings.Contains(got, "the ticket") {
		t.Errorf("calls: %s", got)
	}
	first := filepath.Join(m.Inbox("admiral"), "001-user.md")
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
	roleFile := filepath.Join(dir, ".armada", "roles", "reviewer.md")
	testkit.Write(t, roleFile, strings.Replace(testkit.Read(t, roleFile), "---\n", "---\nmodel: haiku\n", 1))
	letter := filepath.Join(t.TempDir(), "letter.md")
	testkit.Write(t, letter, "Review it.\n")
	calls()
	second := filepath.Join(m.Inbox("reviewer"), "002-admiral.md")
	says(t, "Letter 2: "+second+"\nThe reviewer is started.\n", worktree, "send", "reviewer", letter)
	if got := testkit.Read(t, second); got != "Review it.\n" || !testkit.Exists(letter) {
		t.Errorf("the letter: %q, and the file it was read from stays: %v", got, testkit.Exists(letter))
	}
	if got := calls(); !strings.Contains(got, "--bg -n group/one reviewer --model haiku --tools Read,Bash,Grep,Glob -- You are the reviewer of the Armada voyage \"group/one\". "+
		"Run `armada guide reviewer` and follow it. You have a letter: run `armada inbox`.\n") {
		t.Errorf("calls: %s", got)
	}
	if m = one(); m.Agents["reviewer"].SessionID != "bbbbbbbb-full" || m.Agents["reviewer"].Told != 2 || m.Agents["reviewer"].ToldAt.IsZero() {
		t.Errorf("the reviewer: %+v", m.Agents["reviewer"])
	}
	if out, _ := armada(t, dir, "status"); !regexp.MustCompile(`reviewer      ● working  \d+s  ✉ 1`).MatchString(out) {
		t.Errorf("status: %s", out)
	}

	// One that works is knocked on, and not stopped. So is one that is
	// idle, and the admiral.
	for _, state := range []string{busy, done, asking} {
		fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+state)
		calls()
		if got := write(t, worktree, "reviewer"); got != "The reviewer is told.\n" {
			t.Errorf("a letter to one that is %s: %q", state, got)
		}
		if got := calls(); !strings.Contains(got, knock("bbbbbbbb")) || strings.Contains(got, "--bg") || strings.Contains(got, "rm ") {
			t.Errorf("calls for one that is %s: %s", state, got)
		}
	}
	by(t, "bbbbbbbb")
	// Letters are printed whole, the oldest first. When one cannot be read
	// none is marked read.
	fifth := filepath.Join(m.Inbox("reviewer"), "005-admiral.md")
	testkit.Write(t, fifth, "# Two things\n\n- one\n- two\n")
	if err := os.Chmod(fifth, 0); err != nil {
		t.Fatal(err)
	}
	refused(t, "letter 5: open "+fifth, worktree, "inbox")
	if err := os.Chmod(fifth, 0o644); err != nil {
		t.Fatal(err)
	}
	says(t, "4 unread letters:\n\n"+inboxed(t, second, "")+
		inboxed(t, filepath.Join(m.Inbox("reviewer"), "003-admiral.md"), "")+
		inboxed(t, filepath.Join(m.Inbox("reviewer"), "004-admiral.md"), "")+
		"--- Letter 5 from admiral: "+fifth+"\n\n# Two things\n\n- one\n- two\n\n", worktree, "inbox")
	stdin = "Pass.\n"
	sixth := filepath.Join(m.Inbox("admiral"), "006-reviewer.md")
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
		if got := write(t, worktree, "reviewer"); got != "The reviewer is brought back and told.\n" {
			t.Errorf("a letter to one that is gone: %q", got)
		}
		if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n--bg --resume bbbbbbbb-full --model haiku --tools Read,Bash,Grep,Glob -- "+knockPrompt+"\n") {
			t.Errorf("calls: %s", got)
		}
	}

	// With --interrupt one that works is stopped and told now.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	calls()
	stdin = "Stop that."
	if out := must(t, worktree, "send", "--interrupt", "--from", "admiral", "reviewer", "-"); !strings.HasSuffix(out, "\nThe reviewer is interrupted and told.\n") {
		t.Errorf("interrupt: %q", out)
	}
	if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n--bg --resume bbbbbbbb-full ") || strings.Contains(got, knock("bbbbbbbb")) {
		t.Errorf("calls: %s", got)
	}

	// Stop: one that does not run is left alone.
	fakeclaude.SetSessions(t, "bbbbbbbb "+busy, "dddddddd "+stopped, "eeeeeeee "+ended)
	m = one()
	m.Agents["implementor"] = voyage.Agent{SessionID: "dddddddd-full"}
	m.Agents["tester"] = voyage.Agent{SessionID: "eeeeeeee-full"}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	calls()
	says(t, "reviewer: stopped\nimplementor: not running\ntester: not running\n", worktree, "stop", "reviewer", "implementor", "tester")
	if got := calls(); !strings.Contains(got, "stop bbbbbbbb\n") || strings.Count(got, "stop ") != 1 {
		t.Errorf("calls: %s", got)
	}
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "implementor   ■ stopped") {
		t.Errorf("status: %s", out)
	}
	// A name that is no agent of the voyage stops nobody, and nor do the others
	// beside it.
	for name, want := range map[string]string{
		"admiral":    "the admiral is the user's session",
		"governor":   "the governor is no agent of a voyage: `armada governor --end` ends its session",
		"nosuch":     `voyage group/one has no agent "nosuch": it has reviewer, implementor, tester`,
		"challenger": `voyage group/one has no agent "challenger"`,
		"../../evil": "invalid role name",
	} {
		refused(t, want, worktree, "stop", "reviewer", name)
	}
	if got := calls(); strings.Contains(got, "stop ") {
		t.Errorf("calls: %s", got)
	}
	if testkit.Exists(filepath.Join(m.Folder, "locks", "agent-nosuch")) {
		t.Error("a lock for nobody")
	}

	// A session that does not start leaves the letter in the inbox, and the
	// tree shows that it waits.
	t.Setenv(fakeclaude.IDEnv, "")
	stdin = "Challenge it."
	refused(t, "the letter is in the inbox, but the challenger did not start: claude --bg", worktree, "send", "challenger", "-", "--from", "admiral")
	if m = one(); m.Agents["challenger"].SessionID != "" || m.Agents["challenger"].Told != 0 || len(m.Unread("challenger")) != 1 {
		t.Errorf("voyage: %+v", m)
	}
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "challenger    ○ not started  ✉ 1") {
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
	send("name the voyage with --voyage", dir, "reviewer", "-", "--from", "user")
	send(`no voyage "nine"`, dir, "reviewer", "-", "--from", "user", "--voyage", "nine")
	send(`no role "captain"`, worktree, "captain", "-", "--from", "user")
	send("invalid role name", worktree, "../reviewer", "-", "--from", "user")
	send("invalid role name", worktree, "reviewer", "-", "--from", "../x")
	send("say it with --from <name>", worktree, "reviewer", "-")
	send("the letter: open missing.md", worktree, "reviewer", "missing.md", "--from", "user")
	stdin = " \n"
	refused(t, "the letter is empty", worktree, "send", "reviewer", "-", "--from", "user")
	for _, to := range []string{"admiral", "governor"} {
		send("the "+to+" is the user's session, and is not interrupted", worktree, to, "-", "--from", "user", "--interrupt")
	}
	// An agent of another voyage is nobody here, and nobody Armada knows
	// is nobody anywhere.
	must(t, dir, "new", "two", "--base", "main")
	for _, id := range []string{"bbbbbbbb", "cccccccc"} {
		by(t, id)
		send("say it with --from <name>", worktree, "reviewer", "-")
	}
	if m := find(t, dir, "one"); len(m.Letters) != 0 {
		t.Errorf("letters: %+v", m.Letters)
	}
	// Nothing is sent in a voyage that is closed.
	must(t, dir, "close", "one")
	send("voyage one is closed: `armada resume one` opens it again", dir, "admiral", "-", "--from", "user", "--voyage", "one")
}

// When Claude Code does not take the prompt, an idle role is stopped and
// continued with it. Everyone else is left alone, and the letter waits.
func TestKnockFails(t *testing.T) {
	dir, worktree := started(t, "one")
	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	write(t, worktree, "reviewer")
	t.Setenv(fakeclaude.KnockEnv, "refused")
	told := func(name string) int { return find(t, dir, "one").Agents[name].Told }

	const waits = " could not be told, and the letter waits until it looks in its inbox (claude --resume "
	if got := write(t, worktree, "reviewer"); !strings.HasPrefix(got, "The reviewer"+waits+"bbbbbbbb: ") || told("reviewer") != 1 {
		t.Errorf("one that works: %q, told of %d", got, told("reviewer"))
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
	if got := write(t, worktree, "reviewer"); !strings.HasPrefix(got, "The reviewer"+waits) {
		t.Errorf("one just told: %q", got)
	}
	voyage.Grace = 0
	if got := write(t, worktree, "reviewer"); got != "The reviewer is stopped, continued and told.\n" || told("reviewer") != 5 {
		t.Errorf("one that is idle: %q, told of %d", got, told("reviewer"))
	}
	if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n--bg --resume bbbbbbbb-full ") {
		t.Errorf("calls: %s", got)
	}

	// One that waits for the user is not knocked on, and hears nothing.
	fakeclaude.SetSessions(t, "aaaaaaaa "+waiting, "bbbbbbbb "+waiting)
	calls()
	for _, to := range []string{"admiral", "reviewer"} {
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
	m := find(t, dir, "one")
	if err := m.MarkRead("reviewer", m.Newest("reviewer")); err != nil {
		t.Fatal(err)
	}
	if did, err := reach(dir, &m, "reviewer", false); err != nil || did.said != "knows of it already" {
		t.Errorf("one that has read it: %+v, %v", did, err)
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
	if m := find(t, dir, "one"); m.Agents["governor"].SessionID != "" || m.Agents["governor"].Told != 2 || len(m.Roles()) != 1 {
		t.Errorf("voyage: %+v", m)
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
	refused(t, "governor.json", worktree, "send", "governor", "-", "--from", "admiral")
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
	write(t, worktree, "reviewer")

	// One on a prompt ends the wait; one that is done or gone does when
	// nobody else is at work, and is named when it owes a letter. The one who
	// waits is busy all the while, and does not count.
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+waiting)
	returns(whyPrompt, "reviewer: waits on a permission prompt")
	calls()
	for _, state := range []string{done, asking, ended, stopped} {
		fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+state)
		returns(whyNobody, "These owe a letter: reviewer")
	}
	// It has been told of its letter, so it is not told again.
	if got := calls(); strings.Contains(got, "--resume") {
		t.Errorf("calls: %s", got)
	}

	// A letter ends the wait, before a prompt does, and stays unread.
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+busy)
	go func() {
		time.Sleep(50 * time.Millisecond)
		m := one()
		if _, err := m.Post("admiral", "reviewer", []byte("A question.")); err != nil {
			t.Error(err)
		}
	}()
	letter := filepath.Join(one().Inbox("admiral"), "002-reviewer.md")
	returns(whyLetter, "reviewer (still at work): "+letter)
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+waiting)
	returns(whyLetter, "reviewer (not at work): "+letter)
	stdin = "Hurry."
	must(t, worktree, "send", "admiral", "-", "--from", "user")
	returns(whyLetter, "reviewer (not at work): "+letter+"\nuser: "+filepath.Join(one().Inbox("admiral"), "003-user.md"))
	must(t, worktree, "inbox")

	// While it waits it tells an idle or gone role of a letter that it has
	// not been told of, once.
	for state, want := range map[string]string{
		done:    knock("bbbbbbbb"),
		stopped: "--bg --resume bbbbbbbb-full --tools Read,Bash,Grep,Glob -- " + knockPrompt + "\n",
	} {
		m := one()
		if _, err := m.Post("reviewer", "admiral", []byte("More.")); err != nil {
			t.Fatal(err)
		}
		fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+state)
		calls()
		returns(whyNobody, "These owe a letter: reviewer")
		if got := calls(); strings.Count(got, want) != 1 {
			t.Errorf("calls for one that is %s: %s", state, got)
		}
		if m = one(); m.Agents["reviewer"].Told != m.Newest("reviewer") {
			t.Errorf("told: %+v", m.Agents["reviewer"])
		}
	}

	// One that it cannot start is said once, and the wait goes on.
	m := one()
	if _, err := m.Post("challenger", "admiral", []byte("Challenge it.")); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeclaude.IDEnv, "")
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy)
	stderr := errOutput(t)
	returns(whyNobody, "These owe a letter: reviewer, challenger")
	if got := stderr.String(); strings.Count(got, "the challenger did not start") != 1 {
		t.Errorf("said: %s", got)
	}
	// With another one at work it waits on, and does not try again.
	stderr.Reset()
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy, "bbbbbbbb "+busy)
	go func() {
		time.Sleep(200 * time.Millisecond)
		m := one()
		if _, err := m.Post("admiral", "reviewer", []byte("Pass.")); err != nil {
			t.Error(err)
		}
	}()
	if out := must(t, worktree, "wait"); !strings.HasPrefix(out, whyLetter+"\nreviewer (still at work): ") {
		t.Errorf("wait: %q", out)
	}
	if got := stderr.String(); strings.Count(got, "the challenger did not start") != 1 {
		t.Errorf("said: %s", got)
	}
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
	write(t, worktree, "reviewer")
	m := find(t, dir, "one")
	sessions, err := claude.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if !m.AtWork("reviewer", sessions) || !m.AtWork("reviewer", nil) || m.AtWork("admiral", sessions) {
		t.Error("the grace after a letter")
	}

	// One that is coming back is waited for, and not brought back twice.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	go func() {
		time.Sleep(100 * time.Millisecond)
		fakeclaude.ChangeSessions(t, "bbbbbbbb "+busy)
	}()
	if got := write(t, worktree, "reviewer"); got != "The reviewer is told.\n" {
		t.Errorf("one that is coming back: %q", got)
	}
}

// A command that stops or restarts an agent waits for one that is bringing
// it back, and then goes by what the agent is by then.
func TestOneCommandAtATime(t *testing.T) {
	dir, worktree := started(t, "one")
	fakegh.Install(t, "[]")
	calls := fakeclaude.Install(t)
	m := find(t, dir, "one")
	if _, err := m.Post("reviewer", "admiral", []byte("Review it.")); err != nil {
		t.Fatal(err)
	}
	// meanwhile has another command hold the reviewer, which is not listed
	// yet, and then starts its session and lets go.
	meanwhile := func() {
		t.Helper()
		fakeclaude.SetSessions(t, "aaaaaaaa "+done)
		calls()
		other := find(t, dir, "one")
		unlock, err := other.LockAgent("reviewer")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			defer unlock()
			time.Sleep(100 * time.Millisecond)
			fakeclaude.ChangeSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
			if err := other.Change(func(m *voyage.Voyage) { m.Agents["reviewer"] = voyage.Agent{SessionID: "bbbbbbbb-full"} }); err != nil {
				t.Error(err)
			}
		}()
	}
	meanwhile()
	says(t, "reviewer: stopped\n", worktree, "stop", "reviewer")
	meanwhile()
	says(t, "Voyage one: nothing to restart\n", dir, "resume", "one")
	if got := calls(); strings.Contains(got, "rm ") || strings.Contains(got, "--resume") {
		t.Errorf("resume calls: %s", got)
	}
	// One that is started for the first time while its voyage closes goes too.
	if err := m.Change(func(m *voyage.Voyage) { delete(m.Agents, "reviewer") }); err != nil {
		t.Fatal(err)
	}
	meanwhile()
	must(t, dir, "close", "one")
	if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n") {
		t.Errorf("close calls: %s", got)
	}
}

// A letter that was filed just before its voyage was closed starts and
// tells nobody in it.
func TestReachInClosedVoyage(t *testing.T) {
	dir, _ := started(t, "one")
	if err := (governor.Governor{SessionID: "99999999-full"}).Save(dir); err != nil {
		t.Fatal(err)
	}
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "99999999 "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	stale := find(t, dir, "one")
	for _, to := range []string{"reviewer", "admiral", "governor"} {
		if _, err := stale.Post(to, "user", []byte("Hello.")); err != nil {
			t.Fatal(err)
		}
	}
	other := stale
	if err := other.Change(func(m *voyage.Voyage) { m.Closed = true }); err != nil {
		t.Fatal(err)
	}
	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "99999999 "+done)
	for _, to := range []string{"reviewer", "admiral"} {
		before := stale
		if did, err := reach(dir, &before, to, false); err != nil || did.anew || did.said != "is not told, as the voyage is closed: the letter waits" {
			t.Errorf("the %s: %+v, %v", to, did, err)
		}
	}
	if got := calls(); got != "" {
		t.Errorf("calls: %s", got)
	}
	if did, err := reach(dir, &stale, "governor", false); err != nil || did.said != "is told" {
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
		m := find(t, dir, "one")
		if err := m.Change(func(m *voyage.Voyage) { m.Agents["reviewer"] = voyage.Agent{SessionID: "bbbbbbbb-full"} }); err != nil {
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
	if got := write(t, worktree, "reviewer"); got != "The reviewer is started.\n" {
		t.Errorf("send: %q", got)
	}
	if got := stderr.String(); !strings.HasPrefix(got, "the agent runs, but its pane did not open") {
		t.Errorf("send said: %q", got)
	}
	if m := find(t, dir, "one"); m.Agents["reviewer"].SessionID != "bbbbbbbb-full" {
		t.Errorf("voyage: %+v", m)
	}
	// The same for one that "armada wait" brings back.
	stderr.Reset()
	m := find(t, dir, "one")
	if _, err := m.Post("reviewer", "admiral", []byte("More.")); err != nil {
		t.Fatal(err)
	}
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+stopped)
	by(t, "aaaaaaaa")
	if out := must(t, worktree, "wait"); !strings.HasPrefix(out, whyNobody+"\n") {
		t.Errorf("wait: %q", out)
	}
	by(t, "")
	if got := stderr.String(); !strings.HasPrefix(got, "the agent runs, but its pane did not open") {
		t.Errorf("wait said: %q", got)
	}
	// And for a rename and the panes' labels.
	stderr.Reset()
	says(t, "Voyage two: branch two\n", worktree, "rename", "two")
	if got := stderr.String(); !strings.HasPrefix(got, "The voyage is renamed, but its panes are not: ") {
		t.Errorf("rename said: %q", got)
	}

	// Outside Rex nothing is said.
	t.Setenv("REX_BLOCK", "")
	stderr.Reset()
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "cccccccc "+busy)
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	write(t, worktree, "challenger")
	must(t, worktree, "rename", "three")
	if got := stderr.String(); got != "" {
		t.Errorf("said outside Rex: %q", got)
	}
}

// Stopping an agent leaves the record alone: another command may be
// writing it.
func TestStopWritesNothing(t *testing.T) {
	dir, worktree := started(t, "one")
	m := find(t, dir, "one")
	if err := m.Change(func(m *voyage.Voyage) { m.Agents["reviewer"] = voyage.Agent{SessionID: "bbbbbbbb-full"} }); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(m.Folder, "voyage.json"), old, old); err != nil {
		t.Fatal(err)
	}
	says(t, "reviewer: not running\n", worktree, "stop", "reviewer")
	if m, err := voyage.Find(dir, "one"); err != nil || time.Since(m.Active) < 47*time.Hour {
		t.Errorf("the record was written: %v, %v", m.Active, err)
	}
}

func TestWhenClaudeFails(t *testing.T) {
	dir, worktree := started(t, "one")
	fakegh.Install(t, "[]")
	fakerex.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	write(t, worktree, "reviewer")
	one := func() voyage.Voyage { return find(t, dir, "one") }
	by(t, "aaaaaaaa")

	// A stop that fails is an error; the other roles are still seen to.
	t.Setenv(fakeclaude.FailEnv, "stop")
	m := one()
	if err := m.Change(func(m *voyage.Voyage) { m.Agents["implementor"] = voyage.Agent{SessionID: "dddddddd-full"} }); err != nil {
		t.Fatal(err)
	}
	out, err := armada(t, worktree, "stop", "reviewer", "implementor")
	if err == nil || !strings.Contains(err.Error(), "claude stop bbbbbbbb: fake claude: stop failed") || out != "implementor: not running\n" {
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
		{dir, []string{"open", "one"}},
		{dir, []string{"close", "one"}},
		{dir, []string{"resume", "one"}},
		{worktree, []string{"stop", "reviewer"}},
		{worktree, []string{"wait"}},
		{worktree, []string{"send", "reviewer", "-"}},
	} {
		stdin = "More."
		refused(t, "claude agents", c.dir, c.args...)
	}
	if m := one(); m.Closed || len(m.Letters) != 2 || m.Agents["reviewer"].Told != 1 {
		t.Errorf("voyage: %+v", m)
	}

	// A session that cannot be removed cannot be continued: the letter
	// waits.
	t.Setenv(fakeclaude.FailEnv, "rm")
	stdin = "Now."
	refused(t, "the letter is in the inbox, but the reviewer could not be told: claude rm bbbbbbbb", worktree, "send", "reviewer", "-", "--interrupt")
	if m := one(); len(m.Letters) != 3 || m.Agents["reviewer"].Told != 1 {
		t.Errorf("voyage: %+v", m)
	}

	// Close: an agent's session that cannot be removed stops it, and the
	// voyage stays open.
	if _, err := armada(t, dir, "close", "one"); err == nil || one().Closed {
		t.Errorf("close: %v, closed %v", err, one().Closed)
	}
	// The admiral's goes last, after the close is recorded.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	if _, err := armada(t, dir, "close", "one"); err == nil || !one().Closed {
		t.Errorf("close with only the admiral left: %v, closed %v", err, one().Closed)
	}

	// Remove: nothing goes while a session cannot be removed.
	refused(t, "claude rm aaaaaaaa", dir, "rm", "one", "--yes")
	if !testkit.Exists(worktree) {
		t.Error("the worktree went")
	}
	t.Setenv(fakeclaude.FailEnv, "")
	says(t, "Voyage one deleted\n", dir, "rm", "one", "--yes")
}

// A voyage with only an admiral has no other agent whose end would fail
// first: it stays open, and keeps its worktree, all the same.
func TestCloseWhenSessionsCannotBeListed(t *testing.T) {
	dir, worktree := started(t, "one")
	fakegh.Install(t, "[]")
	fakerex.Install(t)
	t.Setenv(fakeclaude.FailEnv, "agents")
	refused(t, "claude agents", dir, "close", "one")
	if find(t, dir, "one").Closed || !testkit.Exists(worktree) {
		t.Error("the voyage is closed, or its worktree is gone")
	}
	t.Setenv(fakeclaude.FailEnv, "")
	must(t, dir, "close", "one")
	if !find(t, dir, "one").Closed {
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
	if _, err := stale.Post("reviewer", "admiral", []byte("Review it.")); err != nil {
		t.Fatal(err)
	}
	other := stale
	if _, err := other.Post("admiral", "implementor", []byte("Done.")); err != nil {
		t.Fatal(err)
	}
	if err := other.Change(func(v *voyage.Voyage) { v.PR = 7 }); err != nil {
		t.Fatal(err)
	}
	if _, err := reach(dir, &stale, "reviewer", false); err != nil {
		t.Fatal(err)
	}
	if v := find(t, dir, "one"); v.PR != 7 || len(v.Letters) != 2 || v.Agents["reviewer"].SessionID != "bbbbbbbb-full" || v.Agents["reviewer"].Told != 1 {
		t.Errorf("voyage: %+v", v)
	}
}

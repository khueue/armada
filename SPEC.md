# Armada spec

The source of truth for what Armada is. It states intent: what is described
here is what gets built. What is undecided is under Open questions.

## Purpose

Armada takes a change to a repo through a few Claude Code agents: an admiral
the user talks to, and the roles the admiral directs: a challenger, an
implementor and a reviewer to begin with. It shows every voyage and every
agent at a glance, and puts each agent in a pane of the Rex terminal so the
user can watch it work. Beside the voyages sits a governor: an agent the user
talks to, which starts voyages on their word, closes, resumes and forgets them
when asked, makes small changes that need no voyage, and answers questions
about the fleet.

It is one Go binary. The user runs it to see and manage voyages. The agents
run it to write to each other and to read their letters. The governor also
runs it to start, close, resume and forget voyages.

## Terms

The name is Armada in prose and `armada` as the command.

- **Voyage:** one change to the repo, of code or anything else in it, taken
  as far as the user wants: often from an idea to a merged PR. It has an
  id, a name, a worktree, a folder and agents of its own.
- **Id:** what a voyage is, and never changes: the time it started, such as
  `261215-104230`, with a letter added when two start in the same second. Its
  folder and its worktree are named by it.
- **Name:** what a voyage is called, and can change. It is made of letters,
  digits, `.`, `_` and `-`, and may contain `/` to group voyages, e.g.
  `api/rate-limit`. No two voyages of a repo share one. A voyage started
  without a name goes by its id until it gets one.
- **Fleet:** everything Armada has in a repo: the governor and all voyages,
  with their agents.
- **Role:** what an agent is for, and its settings: one file in
  `.armada/roles/`. A repo starts with admiral, challenger, implementor and
  reviewer, and the user edits, adds and removes roles there. The admiral is
  the one role every voyage has.
- **Governor:** the one agent of a repo that is no part of a voyage. It
  stays in the main checkout, beside the tree: the user talks to it to
  start voyages, to close, resume and forget them, to have small changes
  made that need no voyage, and to ask about the fleet. It is one Claude Code
  background session, started the first time it is opened, and its guide is
  the role file `governor.md`.
- **Agent:** one role in one voyage. It is one Claude Code background
  session, started when first needed.
- **Letter:** what one agent writes another: a file. It says itself what it
  is: work to do, a question, a result, or what stopped its writer. Its
  reader judges. Armada knows who it is from and to, and its number.
- **Inbox:** the letters to one agent, in a folder of its own in the
  voyage's folder.
- **Knock:** how Armada tells an agent that it has a letter, without
  stopping what the agent does.
- **Course:** which roles a voyage's change gets, and in what order. The
  user sets it, or agrees to the one the admiral proposes.

## Rules

1. **The user talks to the admiral.** The other agents get their work from the
   admiral, and write to it and to nobody else. Their panes are for watching.
   Nothing enforces this: a pane is a real session and accepts input.
2. **Claude Code runs the agents.** Armada starts, lists, resumes and removes
   Claude Code background sessions. It has no agent loop of its own, calls no
   model, and renders no conversation.
3. **The terminal draws the panes.** Armada draws the tree of voyages and
   agents. Rex opens the panes, each running `claude attach`, to the right
   of the tree in the same tab. Armada keeps no Rex ids: a pane is labelled
   `<role> · <voyage>`, the role first as it tells a voyage's panes apart
   when the label is cut short, and Armada finds the pane by that label: a
   pane is Armada's when its label names one of the voyages. The governor's
   pane is labelled `governor · <repo>`.
4. **Letters between agents.** Agents write to each other in plain files in
   the voyage's folder. The chain is governor, admiral, roles, both ways.
   The guides keep it: Armada checks nothing about who writes to whom. An
   agent needs to know nothing about another agent's session, and letters,
   inboxes and numbers know nothing of Claude Code.
5. **One worktree per voyage.** Every agent of a voyage works in the same
   git worktree, which Armada creates and removes. One implementor per
   voyage: work that splits is two voyages.
6. **Only documented interfaces**, with one exception. Armada reads Claude
   Code's and Rex's command output, and the variable in which each says where a
   command runs. The exception is one field of the record Claude Code keeps of
   a session, which tells a turn from the time between turns: see What Armada
   relies on. Where the record does not say, Armada goes by the command output
   alone.
7. **Small.** Standard library first, and one binary with no daemon. Nothing
   runs when no `armada` command is running, except the agents themselves.
8. **No course is built in.** Which roles a change gets, and in what order,
   is the user's to say. Armada's code knows the admiral, the governor,
   `voyage.json`, `letters/` and `locks/`, and nothing else by name: the
   other roles and the files an admiral writes are what the role files say.
   Armada comes with the admiral, three roles for it to hand work to, the
   governor and a course it suggests, and all of them are files the user
   edits.
9. **The governor acts on voyages as wholes, and commands none.** On the
   user's word it starts a voyage, closes one, brings one back and forgets
   one, and it answers questions about them. It may write to a voyage's
   admiral, and the admiral to it, and it writes to no role. It gives no go:
   the user's go on a plan goes to the admiral, in the admiral's pane. It
   deletes no voyage: that is the user's, with `d`. The small changes it makes
   itself are in the main checkout and never in a voyage's worktree. Its guide
   says so, and nothing enforces it.
10. **A new build changes only what Armada wrote.** A role file is the
    user's to change in any way. A new build replaces one that nobody
    changed, merges its new default into one that was changed, and leaves
    alone one that does not carry Armada's mark. It keeps the files as they
    were, says what it did, and offers to go through it. Only the screen
    and `armada init` update a repo, and never an agent's command.

## A voyage's life

**New.** Armada fetches the base, creates the branch and worktree, writes
`voyage.json`, and starts the admiral in the worktree. Its first message names
the voyage, or says that it has no name yet, names its folder and says to run
`armada guide` and follow it. A text the voyage is started with is its first
letter: from the governor when the governor's session started it, and
otherwise from `user`. The first message then names the admiral's inbox too.
Without text, the admiral asks the user what the change is. When the admiral
does not start, for one because Claude Code does not trust the folder, the
voyage stays: Armada says that `armada resume <name>` starts it once the cause
is gone.

**From the governor.** A voyage the governor starts is an `armada new` with a
name and a text: the user's words in quotes, as they said them, and what they
pointed at, such as a ticket's id. The letter names the governor as its
writer. The admiral takes the quoted words as the user's own, and the rest as
something to read: never a go and never a decision. When the user's words
already set the course, the admiral follows it. Otherwise it ends its first
turn on what it needs from the user, a course to say yes to or one question:
the user is not in its pane yet, and the admiral's line in the tree says that
it waits. The governor does not open the voyage and does not follow it.

**The course.** The user sets it: "just have this reviewed", "implement
it, no review". When the user has not said, the admiral proposes a course
that fits the change, with which roles, in what order and where it ends.
It gets the user's yes to that, and to the plan when there is one, before
anything is built. When the plan changes after the yes, it says what
changed and why. It edits the repo's files itself only when the user tells
it to.

**The name.** A voyage without a name gets one from the admiral as soon as
it knows what the voyage is for, with `armada rename`, and before anything
is pushed. The admiral tells the user the name.

**Work.** The admiral writes to a role with `armada send`, and goes on or ends
its turn. Armada tells it when a letter comes for it. It reads the letter,
judges it, and hands out what follows in new letters. A letter that asks for
work points to the plan when there is one, and otherwise holds what the plan
would. One that asks for a review names the PR or the commits, and the base.
The implementor commits on the voyage's branch, also where the repo's
instructions say not to, as the worktree is the voyage's own: one commit for
each part that stands by itself and passes the checks, so that a reader can
review them one at a time. A role ends on a letter with its result. It writes
along the way when something changes what the admiral would do: a blocker, a
question, a finding that cannot wait, or a plan that turns out wrong. The
implementor then goes on with what does not depend on the answer. Several
letters may be written before any is answered.

**An open question.** A letter can reach the admiral while its question to
the user is open, and the knock gives it a turn. It deals with the letter and
ends on the question again, so that the user finds it last in the pane. The
governor does the same, and for it the tree depends on it: it shows as waiting
for the user only when Claude Code says that its last turn ended with a
question.

**A large change.** What the admiral's guide suggests: a plan, a challenge of
it, the user's yes, the implementation, a draft PR and a review. The admiral
pushes, opens the draft PR, records it with `armada pr` and sees that CI
passes. The reviewer reads CI's results when there is a PR. What tests cannot
show, such as a text an agent follows, the admiral tries for real. Merging,
marking a PR ready, deploying and releasing happen on the user's word.

**The summary.** When the course is done the admiral writes `summary.md` in
the voyage's folder: what was asked for, what the user decided, what changed
and where it is, what was tried and what was not, what is still open and what
is left for the user. It tells the user the same, shorter. `notes.md` is for
what it writes down along the way, and for what the roles say that a later
reader needs.

**Comments.** Armada does not look for PR comments. When the user says that
some have come in, the admiral shows the user what it would fix, what it would
answer and the replies. It posts them on the user's yes.

**Close.** The user closes a voyage, with `c` in the screen or with `armada
close`. The admiral runs `armada close` only when the user asks it to close the
voyage, and not when asked only to delete the worktree or the branch. `armada
close` stops and removes the sessions of the voyage's agents and closes the
voyage's panes. The admiral's session goes last, after everything else is done
and recorded: when the admiral runs the command, removing its session ends the
command too. The voyage is marked closed before the first agent is stopped, so
that no letter starts one again, and it is open again when an agent cannot be
stopped, but for the admiral: by then the rest is done, so the voyage stays
closed, and the command says what went wrong. When Claude Code cannot list its
sessions, the close does nothing. `armada close` removes the worktree only when
the branch's PR is merged or closed, the worktree is clean and nothing is
unpushed; otherwise it leaves the worktree and says why, or says that it was
gone already. It looks the PR up with `gh`, and when that fails the worktree
stays. The branch and the voyage's folder stay, and the voyage shows as done.

**Delete.** `armada rm`, and `d` in the tree, take a closed voyage away: any
sessions and panes it still has, its worktree with whatever is in it, its
local branch and its folder. The remote branch and the PR are left alone. An
open voyage is refused: close it first. Before deleting, it names what exists
nowhere else: changes that are not committed, commits that no remote has, the
files and folders in the voyage's folder by their names, such as `plan.md`,
`notes.md` and `summary.md`, and how many letters there are.

**Forget.** `armada forget`, and `f` in the tree, take a closed voyage off
the tree and out of `armada status`, and lose nothing: its folder, its
branch, its worktree if that stayed, and its PR are as they were, and
`voyage.json` notes that it is forgotten. So a closed voyage stays under
CLOSED until the user forgets it or deletes it, or for good. An open
voyage is refused: close it first. `armada forget` without a name lists
the forgotten voyages, and `armada forget --undo <name>` brings one back
among the closed. A forgotten voyage keeps its name, which a new voyage
cannot take, and `armada rm` deletes it by that name. Resuming one opens
it again, as long as its worktree is there.

Deleting `.armada/` by hand takes the worktrees with it, and whatever in
them is not committed. The sessions and the branches stay, and git still
lists the worktrees until `git worktree prune`.

**Resume.** After a restart of the machine or of Rex, `armada resume` finds
the sessions of the voyage's agents by id and restarts, from their
transcripts, the ones that no longer run: the admiral, and every agent that
owes a letter, see Letters. It tells them nothing. Each comes back idle, with
its whole conversation, and takes no turn until someone talks to it: the user
to the admiral, the admiral to an agent with a new letter. Work that was cut
off stays so until the admiral writes, and its `armada wait` is gone: its
guide says to ask its agents where they stand. Until someone talks to them the
admiral shows as waiting for you, as any admiral between turns with no agent
at work, also when it has letters that it has not read. The other agents show
as idle. An agent that owes nothing comes back with its next letter. An
admiral that never started is started, with the first message that `armada
new` would have given it. Resuming a closed voyage opens it again, as long as
its worktree exists.

## Letters

**A letter** is a file in the inbox of the one it is to:
`letters/<to>/<number>-<from>.md` in the voyage's folder, such as
`letters/admiral/004-reviewer.md`. The numbers are one count for the whole
voyage, so they say in what order its letters were written. The number is
taken and the file put in place whole while no other command changes the
voyage. The governor's letters are kept in the voyage they are about.

**Sending.** `armada send <to> <file>` copies the file into the inbox, or reads
the letter from stdin for `-`. Who it is from is the session that runs the
command, as Claude Code names a session to the commands it runs, in
`CLAUDE_CODE_SESSION_ID`: an agent of the voyage, or the governor. Run by no
session, as in a shell, it is the user. From a session Armada does not know, or
of another voyage, nothing is sent. The voyage is the one whose worktree the
command runs in, or the one `--voyage` names, which is how the governor writes.
A letter is refused when it is empty, when it is to a role that has no file, or
when the voyage is closed.

**Reading.** `armada inbox` says how many unread letters the caller has, and
prints them whole, the oldest first, each under a line with its number, who
wrote it and where it is. Claude Code cuts a long output: the number tells an
agent that it has not seen them all, and every guide says to read such a
letter from its path. The inbox then marks them read, up to the last one it
printed. Nothing else marks a letter read. When a letter's file cannot be read
it says so, and marks none of the voyage's letters read. In the main checkout
the inbox is the governor's: its letters in every voyage, with the voyage's
name in each line. When anyone but the governor's own session looks there,
they stay unread.

**Telling the reader.** When a letter is filed Armada makes sure that its
reader hears of it. What it does follows from the reader's session:

| The reader | Armada |
| --- | --- |
| Runs | Knocks: hands the session the prompt "Armada: you have a letter. Run `armada inbox`." One that works reads it between its steps and goes on, an idle one takes a turn |
| Runs, and waits on a permission prompt or another question in the middle of a turn | Does nothing: the letter waits. One that ended its turn with a question is idle, and is knocked on |
| Is a role that does not run | Continues its session from the transcript, with the same prompt, and opens its pane again |
| Is a role the voyage has no agent for | Starts it, with the role's model and tools. Its first message names its guide, and says that it has a letter |
| Is an admiral or a governor that does not run | Does nothing: they are the user's sessions, which no letter stops, continues or starts. The letter waits, and the tree shows it |

When a knock fails, an idle role is stopped and continued with the prompt. A
role that works, the admiral and the governor are left alone. The letter is in
the inbox whatever happens, and every guide says to look there: the roles'
also between steps and before they end, the admiral's and the governor's also
before they end a turn. Those two need it most: a letter that comes while one
of them is on a prompt, or whose knock fails, is not announced again.

Nobody is told twice of the same letter. One session is started or continued
by one command at a time: the others wait, and then look again. So do the
commands that stop or restart agents, `armada stop`, `armada close` and
`armada resume`. In a voyage that was closed meanwhile nobody is told but the
governor, and no agent is started: the letter waits. A session that was told
of a letter less than 15 seconds ago may look idle or gone without being so,
as Claude Code takes a moment to list it as working: it is then knocked on,
and not stopped, continued or started again.

Sending interrupts nobody. A role that should read a letter at once is stopped
first, with `armada stop`: the letter then brings it back.

**Running, idle and gone.** A session runs when Claude Code lists it with a
status, which it does as long as the session has a process. One that is listed
without is gone, as a stopped one is. An agent is at work while its session is
busy, also when that is only a background command, and in the first 15 seconds
after it was told of a letter. It is idle when it runs, is not at work and
waits on no permission prompt. This is what sending and `armada wait` go by.
The tree shows what the session does, so a role that was told of a letter a
moment ago may show as idle there, see The screen.

**Owing a letter.** An agent owes a letter when it has unread letters, or has
sent none since it read its newest one. One that owes nothing is not thereby
done: any letter it sends counts, so it may have written a note along the way
and died. The admiral tells by what the letter says, and its next letter
brings the agent back.

**`armada wait`** is the admiral's watch for trouble, and a second way to hear
of letters. It leaves its caller out and marks nothing read. It looks every 3
seconds, and returns for one of three reasons. The first line of its output
says which, in the same words each time:

- "You have unread letters: `armada inbox` prints them and marks them read."
  Then who each is from, where it is, and whether its writer is still at work.
- "An agent waits for the user in the middle of a turn: tell the user which."
  Then who, and on what, such as a permission prompt. Letters go before this.
- "Nobody is at work: write to those that owe a letter, or go on." No other
  agent of the voyage is at work. Then the roles that owe a letter.

It exits with 0 for all three, as Claude Code shows a background command that
exits with anything else as one that failed. Only an error, such as a caller
that is no agent of a voyage, exits with another code.

It watches, and tells nobody anything: a role that has not been told of its
letter owes one, and the admiral writes to it. The admiral runs it as a
background command, so Claude Code wakes the admiral when it returns. The knock
wakes it too, but not for every letter: one that comes while the admiral is on
a prompt, or whose knock fails, is announced by nothing but a running `armada
wait`.

## The governor

The governor is the one agent outside the voyages: a Claude Code
background session in the main checkout, which the user talks to beside
the tree. "Start a voyage on ticket 1234" is the kind of thing it is told.
It reads what the user points at, names the voyage, and starts it with
`armada new <name> -- <text>`: the admiral then has a name and the
user's words from its first turn. It answers questions about the fleet
from `armada status`, the voyages' folders and their branches.

It also closes, resumes and forgets voyages, and only on the user's word: the
ones they name, or the ones that fit a rule they give. "Close every voyage that
is finished and pushed" is checked voyage by voyage, against the tree, git and
the PR, before any is closed, and the governor then says which it closed and
which it left, and why. What a word of the rule means, such as "finished", it
judges itself, and it says how it read the rule. A close loses no work, see A
voyage's life, but it cuts off a turn under way: a voyage with an agent that
works, or that waits on a permission prompt, stays open, unless the user named
it. So does one with an agent whose turn is about to start, as it got a letter
in the last 15 seconds. An admiral that waits between turns keeps no voyage
open, so a close by a rule may end a command that it runs in the background,
such as one that watches CI. The governor closes by a rule with `armada close
--idle`, which refuses in those cases and names the agent. A voyage that it
resumes is not shown, as it would take the governor's place. It deletes no
voyage: what `armada rm` takes may exist nowhere else, so that stays the
user's, with `d`.

It acts on voyages as wholes and commands nothing inside one. It writes to
no role, stops and renames nothing, changes nothing in a voyage's folder or
worktree, and gives no go for the user.

It may write to a voyage's admiral, with `armada send --voyage <name> admiral
-`, and an admiral may write to it, with `armada send governor -`: see
Letters. What it writes and what it does with an admiral's letter is its own
judgment. Once a voyage is started the user talks to its admiral, and the go
on a plan is given there. So no second layer stands between the user and what
changes the repo. After starting a voyage the governor stays where it is: the
voyage shows in the tree, and its admiral's line says when it waits for the
user, so several voyages can be started in one breath.

**Small changes.** For a change too small for a voyage the user asks the
governor, and it works in the main checkout as any Claude Code session does:
edits, branches, commits. The asking is the go. It commits on the default
branch only when told to, and pushes or opens a PR only when asked. On a
branch the change has nothing to do with, it says so before it edits. It
changes nothing there that the user did not ask for, as the checkout is the
user's and no worktree. Its guide says little more on these, so that it stays
free in form. Armada keeps no record of them. The governor is busy while it
makes one, and its conversation fills faster, so it is ended more often. Where
git does not know `origin/HEAD`, a voyage starts from the branch the main
checkout is on, so while that is another than the default one the governor
names the voyage's base itself.

Armada knows no ticket system, and no other place a change comes from.
The governor reads a ticket with whatever tools its session has, the
user's connectors among them, which is why its file names no tools. What
a repo wants it to know, such as how voyages are named there, goes in
that repo's `governor.md`.

Its session's id is in `.armada/governor.json`. The session starts the first
time the governor is opened, and is told to run `armada guide governor`. One
that has no process, as after a restart, shows as stopped, whether Claude Code
still lists it or not, and opening the governor brings it back from its
transcript, idle and with its conversation. Ending it, with `c` on its line or
`armada governor --end`, removes the session, closes its pane and removes the
record: the next governor is a new session that knows only its guide. That is
how a conversation grown long is left behind. One command at a time starts the
session, brings it back or ends it: the others wait, and then look again.

**An old guide.** The governor outlives new builds and edits of its role
file, and follows the guide it has read. `governor.json` holds the mark of
that guide: the start of the SHA-256 of what `armada guide governor`
printed, twelve characters. It is noted when the session starts, and again
each time the session itself runs the command. Armada knows who asks
because Claude Code names a session to the commands it runs, in
`CLAUDE_CODE_SESSION_ID`: anyone else who reads the guide, the user in a
shell among them, changes nothing. When the file gives another guide than
the one noted, the governor's line says `old guide`, in the tree and in
`armada status`, and `armada governor` says what to do. Told to run
`armada guide governor` again, the governor follows the new guide and
keeps its conversation. Ending its session gives a new governor on the
new guide. A governor from before the note has none, and nothing is said
of it.

A voyage's agents are not followed this way. They finish the voyage on
the guides they started with.

## The screen

Every voyage of the repo, in one tree, with its agents and their states.
Several voyages are usually under way at once, and the tree is how the user
gets to the one they want. Over the tree stands Armada's name in three lines
of box-drawing characters, the FIGlet font Tmplr, in the sea's blues, lighter
at the top. In its top left, before the stem of the d, is the build's version:
a tag, or a commit's short hash, with a `+` when the checkout had changes that
were not committed. One too long for the room there is cut. Under the logo
stands the repo's name, in the text's own colour after a dim `repo: `, and
then the filter's line over the tree:

```text
d4213a5   ┓
┏┓┏┓┏┳┓┏┓┏┫┏┓
┗┻┛ ┛┗┗┗┻┗┻┗┻
repo: infra

/ filter

  governor         ○ idle

TODAY
  api/pagination
  ├─ admiral       ! waiting for you  ✉ 1
  ├─ challenger    ■ stopped
  └─ implementor   ○ idle

▸ api/rate-limit      PR #128
  ├─ admiral       ○ idle
  ├─ challenger    ○ idle
  ├─ implementor   ○ idle
  └─ reviewer      ● working  12m

  docs-install-guide
  └─ admiral       ! waiting for you

CLOSED
  fix-login-redirect  PR #117
```

`make demo` shows this tree, over the voyages in `example/`, with the `▸` once
Enter has shown that voyage.

**What is shown beside the tree** has a `▸` before its name, in a colour of its
own, violet: a voyage, or the governor when it is shown in a voyage's place.
The governor, the voyages and the agents stand two columns in from the
headings, to leave room for it, also when nothing is shown and outside Rex.
Shown is what Rex says: what has a pane with Armada's label in the tree's own
tab, whoever opened it. So a voyage opened there with `armada open` has the
mark, and one whose panes the user closed has not. The screen asks Rex at each
refresh and after each action. When Rex fails, or does not answer within a
second, nothing has the mark, and the tree is drawn and refreshed all the same.
`armada status` has neither the mark nor the two columns.

The tree has three sections. **TODAY** holds the open voyages that changed
today, and **OLDER** the other open ones. A voyage changes when it is
created or renamed, when a letter is sent or read or an agent told of one,
when `armada pr` is run on it, and when it is closed, resumed, forgotten or
brought back. In these two, voyages are sorted by name, so the ones that
share a prefix before a `/` sit together, and an empty line parts them. A
voyage's line shows its full name.

**CLOSED** comes last, with the closed voyages, the one that changed last
first: mostly the one closed last. A closed voyage is one dim line without its
agents; `r` on one resumes it. More than nine of them fold into their heading,
which says how many they are, such as `CLOSED (14)`. Enter on it shows them,
and Enter again folds them. The screen starts with them folded, a filter shows
those it lets through, and `armada status` shows them all. A forgotten voyage
is in no section, see A voyage's life.

A section without voyages is not shown. A heading cannot be selected, but
for the one of closed voyages that fold.

Over the sections stands the governor's line, with its state in the agents'
column: not started before its first session, and then working, idle, waiting
for you or stopped. Between turns it is idle, unless Claude Code says that its
last turn ended with a question. It reads `governor`, in lower case as the
roles are, and stands where a voyage's name does, but is not bold: the
governor is part of no voyage. After its state it says `old
guide` when its guide has changed since its session read it, see The governor,
and then shows its unread letters, as an agent's line does. Enter on it shows
the governor beside the tree, where a voyage would be shown: it starts the
governor's session the first time, and brings a stopped one back. `g` does the
same from anywhere in the tree. `c` on it ends its session, after a question.
The other keys of a voyage do nothing there. The tree opens with the first
voyage selected, and with the governor when there is no voyage.

`/` starts the filter, and the tree follows every key typed. It keeps the
voyages whose name holds the filter's letters in their order, though not side
by side, in either case: `apr` finds `api/rate-limit`. A pull request is found
by a piece of it as it stands: `128`. A space parts the text, and each part
must be found: `apr 128`. The voyages kept have all their agents and keep
their order, and the line says how many are left: `/ api  2 of 4`. When none is
left the tree says so. While the filter is typed the letters are text, so only
the arrows move; Enter keeps the filter and gives the keys back to the tree,
and Esc clears it. Under a kept filter Esc clears it before it quits. A
refresh keeps the filter. A voyage started with `n` that the filter would hide
takes the filter away, so it is shown. The governor's line stays whatever the
filter says. `armada status` has no filter.

- **Agent states:** what the session does, and nothing about what was asked of
  it. Working (the admiral and the governor only while they take a turn;
  another agent also while a background command of its runs), idle (between
  turns), waiting for you (a permission prompt, or the admiral when nobody in
  the voyage is at work, see When the admiral waits below; the governor also
  after a turn that Claude Code says ended with a question), stopped (the
  session is gone or was stopped: the next letter or `armada resume` brings a
  role back). A working role's line also says for how long: since it was last
  told of a letter.
- **Unread letters:** `✉` and how many, last on the line of an agent that
  has any, and on the governor's.
- The admiral comes first, then the other agents in the order they got their
  first letter. A role without an agent in the voyage has no line, unless a
  letter waits for it: then it shows as not started.
- Each state has a mark before it, so the states are told apart without their
  colours: `●` working, `○` idle or not started, `!` waiting for you, `■`
  stopped. An agent that waits for the user stands out by colour too. The
  voyage's own line has no mark for it.
- The agents hang off their voyage by dim lines, and an empty line parts
  two voyages, unless both are closed. The screen keeps one column of
  margin, and the selected line is a grey bar from one edge of the pane to
  the other, on which the states keep their colours.

**When the admiral waits.** An admiral that runs, and is on no permission
prompt, shows one of three states:

| The voyage | The admiral shows |
| --- | --- |
| The admiral is in a turn | `● working` |
| A role of the voyage is at work | `○ idle` |
| Otherwise | `! waiting for you` |

So its `!` says that no agent of the voyage is in a turn or at work, and that
it is the user's move: to answer, to say what comes next, or to close a voyage
that is done. A command that the admiral itself runs in the background does
not count as work, though the admiral takes a turn when it ends.

At work is what it is to `armada wait`, so also in the first 15 seconds after
a role was told of a letter, see Letters. In the same way an admiral is idle
for 15 seconds after it was told of a letter that it has not read, or after
the letter was filed when it was never told: its turn is about to start. An
older letter starts no turn by itself, as after a knock that failed, so then
the line has both the `!` and the `✉`. A role on a permission prompt is not at
work, so with no other at work both it and the admiral wait for the user.

What the rule does not show is a question that the admiral asks while a role
works: the `!` comes when the role is done.

Enter shows the selected voyage beside the tree, in the same tab, and
focuses the selected agent's pane:

```text
┌─────────────┬────────────────────┬──────────────┐
│ armada tree │ admiral            │ challenger   │
│             │                    ├──────────────┤
│ ▸ voyage a  │                    │ reviewer     │
│   voyage b  │                    │              │
└─────────────┴────────────────────┴──────────────┘
```

The tree keeps a fifth of its pane when the first pane opens, and the border
is the user's to drag from there. The tree fits whatever width it has: a
line that is too long is cut with an ellipsis, and the keys and messages
under the tree wrap. A tree taller than its pane scrolls to the selection.
The admiral has the left of the rest, and the other agents share the right,
top to bottom. One voyage is shown at a time: Enter on another voyage closes
the panes of the one shown and opens the new one's. The governor takes a
voyage's place in the same way, in one pane, and a voyage takes the
governor's. A pane is a view of a session, so closing it stops nothing, and
opening it again shows the whole conversation. Only panes Armada labelled
are closed: the user's own panes in the tab are left alone. On a voyage's
line Enter focuses the admiral.

Keys: up and down (or `k` and `j`) move, Enter as above, `/` filters, `n`
starts a voyage, `c` closes the selected one, `r` resumes it, `f` forgets it,
`d` deletes it, `g` opens the governor, `?` explains the keys, `q` or Esc
quits. Under the tree they stand in three groups, a line each: getting around,
the voyages in the order of their lives with deleting last, and the rest. A
group that is too long for the pane wraps within itself. While the screen has
news of an update, `u` goes through it with Claude and Esc puts it away, see
Updates. `n` starts a voyage at once, from the default base, without a name and
with no letter for the admiral: it asks for nothing, as the admiral names the
voyage when the user has said what it is for. A voyage is given a name from the
start with `armada new <name>`. In Rex a new voyage is shown at once, as Enter
would show it, with the admiral's pane focused; so is a resumed one. `c` asks
first, and only `y` closes. `d` asks too, with the question `armada rm` puts,
and says so when the voyage is not closed. `f` asks nothing, as forgetting
loses nothing. One action runs at a time; the line under the tree says what is
under way, and then how it went, with `✓` in front when it went well and `✗`
when it did not, and an empty line before the keys. Quitting closes the agents'
panes beside the tree, the governor's too, as they belong to it, and stops no
session. Panes that `armada open` made from a shell stay until the user closes
them.

`?` explains the keys: the lines of keys under the tree become a list, a
line or a few per key, of what it does, whether it asks first and what is
kept. Enter and `c` are explained for the selected line, as they do other
things on the governor and on the heading of closed voyages. `?` or Esc
folds the list again. In a pane too low for all of it the tree keeps its
selected line and the list is cut. The screen starts with the short lines.

The tree refreshes from `claude agents --json` and the voyages' files every 3
seconds, in Rex also from its list of panes, and keeps the selection on the
same agent. For a session that the list calls busy it also reads Claude Code's
record of the session, which says whether the session takes a turn or sits
between turns with a background command running.

**A first run.** In a repo without `.armada/` the screen shows no tree. It
lists what setting up does: it makes the folder, writes a file for each role
that Armada comes with, by name, and adds the line to `.gitignore`, or leaves
that file as it is when git ignores the folder already. Enter sets it up as
`armada init` does, and the tree follows at once, with a line on what to do
next: `n` starts a voyage and `g` opens the governor. Nothing more is asked and
no session is started, so a new user is in the tree after one key. `q` or Esc
quits with nothing written.

**A new build.** The screen keeps running the build it was started from,
while the agents it starts run whatever `armada` is on their `PATH`. When
the file it runs from changes, as after an install, the screen says so in
a line over the keys, until it is quit and started again.

Armada is made for Rex, and Rex is what its users are told to run it in.
Outside Rex it still starts, as a fallback nobody is promised: there are no
panes, Enter attaches the terminal to the selected agent, or to the
governor, with `claude attach`, and leaving the session returns to the
tree.

## Roles

A role is a file, `.armada/roles/<role>.md`, made to be read and edited by
hand:

```markdown
---
description: Reviews a change against what was asked for. Does not edit.
model: opus
tools: Read, Bash, Grep, Glob
---

You review one change against its plan…
```

- **`description`:** one line saying what the role is for. The user and the
  admiral choose a role by it.
- **`model`:** a Claude Code model name or alias. Without it the agent runs
  on the user's default.
- **`tools`:** the built-in Claude Code tools the agent gets. Without it,
  all of them.
- **`default`:** Armada's own line, in a file that started as one of its
  defaults: the mark of that default, by which a new build updates the
  file, see Updates. A file without it is the user's alone.
- **The rest** is the role's guide: what `armada guide <role>` prints, before
  what Armada adds.

The settings are optional, and a file without the `---` lines is all guide. A
settings line that starts with `#` is a comment. A line that is not `name:
value`, or a setting Armada does not know, is an error that names the file and
the line. A role's name is its file's: lower case letters, digits and `-`.

The files are the roles: Armada has no others. A set-up writes five, each with
its `model` line commented out with a `#`, so they run on the user's default
until the user removes the `#`. From then on the files are the user's. A file
that is removed is a role that is gone, and without `admiral.md` no voyage
starts. No update brings a deleted file back: `armada init` does, as that is
asking for it.

One of the five is `governor.md`, the governor's guide. It is a role file in
its form, and may name a model and tools, but it is no role of a voyage: it
gets no work from an admiral, and the admiral's list leaves it out. Without
it the governor does not start, and Armada says that `armada init` writes it
again. Armada uses nothing from `~/.claude/agents/` and no skill.

A change to a role's file counts from the next time Armada starts or
continues the role's agent: its model and tools are given on every start
and every resume, and a new guide is read by an agent that starts. An agent
that has read its guide keeps it.

**The guide.** An agent's first message tells it to run `armada guide`, the
admiral, or `armada guide <role>`, and to follow it. The admiral's ends with
a list Armada adds, of every other role with its description, so a new role
is known to the admiral without an edit to the admiral's file. Every guide but
the admiral's and the governor's, which have their own, ends with how letters
are read and written, which Armada adds too: so a role the user writes knows
it. The guides Armada comes with are in `internal/role/defaults/`, and that
section in `internal/role/letters.md`.

They share one shape: who the agent is, then what it does and what it does
not, unless told otherwise. All of them say to write letters in plain English,
to open with what the letter is and what its writer needs from the reader, and
to leave out what the reader does not need and nothing that they do. The
user's word goes before any guide. A letter from the admiral goes before its
agent's guide, and the admiral needs the user's word to have an agent do what
that guide says not to. The rest is left to the agent's judgment: a guide
holds what matters to the user and what Claude cannot know by itself, such as
Armada's commands, which the admiral's and the governor's guides explain at
the end. Those two also keep track of open questions, and try to get them all
answered.

**Working on the roles.** `armada role edit` starts a session that reads the
role files, asks what the user wants, and edits them. Before it finishes it
settles with the user how the other files follow: whether the suggested
course gets a step for the role, what a letter to it holds, what the admiral
does with its result, and that no guide names a role that is gone.

**Permissions.** Every agent starts in the user's default permission mode,
with its role's tool list as the fence: the reviewer and challenger Armada
comes with have no Edit or Write. An agent that stops on a prompt shows it
in its pane, and the tree marks it. The guides' rules against changing live
systems are not enforced. The tool list covers Claude Code's built-in tools
only: an agent still has the user's MCP tools, and one with Bash can write
files whatever the list says. The governor has no tool list, and is let
edit in the main checkout, see What Armada relies on. What it leaves alone,
such as the voyages' worktrees, is its guide's rule, and no fence.

## Updates

The defaults that Armada comes with change from build to build, and a
repo's role files are the user's to change. An update brings the first to
the second without losing anything of the user's.

**The mark.** A role file that Armada writes carries the line
`default: <mark>` as the last of its settings. The mark is the start of the
SHA-256 of the default the file started from, twelve characters. It stays
with the file wherever the file goes, so a file copied to another repo
still says which default it follows. A file whose text without that line
has the mark as its hash is one nobody changed. A file without the line is
the user's alone, by writing it themselves or by taking the line out, and
no update touches it.

**The kept defaults.** Every default a repo has been offered is kept in
`.armada/defaults/<mark>.md`, as Armada had it. That is what a changed file
is compared with. `armada.json` lists, per role Armada comes with, the
marks of the defaults the repo has been offered, oldest first.

**What an update does**, to the file of each role the build comes with:

| The file | Its default in this build | The update |
| --- | --- | --- |
| Not changed since Armada wrote it | Another | Replaces it with the new default |
| Changed by the user | Another | Merges the new default's changes into it, as `git merge-file` does with the kept default as the base, and gives it the new mark. On a conflict it leaves the file as it is |
| Either | The same | Nothing |
| Deleted by the user | Any | Nothing. `armada init` writes it again |
| Never there, and never offered | New with this build | Writes it |
| Marked with a default the repo has no copy of | Another | Replaces it when nobody changed it. Otherwise leaves it as it is: it has nothing to compare with |
| Without a mark | Any | Nothing |

A file in conflict, and a changed file from elsewhere, wait for the user:
every update finds them again and says so. A file with conflict markers
is never written, as an agent would read it as its guide.

A build whose default a repo has had and left behind is an older build
than one that has been there. It leaves that role's file alone, so going
back to an older build undoes nothing. The price is that a default changed
back to an earlier wording does not reach a repo that has had both.

**When.** The screen updates when it starts, before its first load, and
`armada init` updates when it is run. No other command does, so no agent
changes a role file by calling Armada. An agent reads its guide when it
starts, so an update counts for the agents started after it. The voyages
under way finish on the guides they have. The governor stays, and its line
says when it follows an old guide, see The governor.

**What is kept.** An update keeps the files it changes, as they were, in
`.armada/updates/<id>/before/`. `<id>` is the time, as a voyage's. What it
did to each file, with the marks of the defaults, is in `armada.json`.

**The news.** `armada.json` holds the last update that changed files until
the user has read it. While it does, and while a file waits, the screen
says in a line over its keys what the build did, such as "This build of
Armada replaced admiral.md with its new default and merged a new default
into reviewer.md." `u` opens Claude Code in the screen's terminal, in the
main checkout, to go through it: what is new in each default, whether a
merged file still reads well, the files that wait, which it merges with
the user, and whether the governor follows an old guide. It changes a role
file only with the user's yes. When it ends the news is read, and the
screen says only what still waits. Esc puts the news away without the
session, and reads it too. The session is on offer after every update that
changed a guide, also one that went without a hitch: it is how the user
learns what changed. From a shell, `armada init` says the same line and
where the old files are.

**A first set-up is no update.** A repo that gets its role files for the first
time has no news, and the screen offers no session: the user is in the tree
after one key.

**The layout.** `armada.json` also holds the layout of `.armada/`, a
number that goes up when a build must change what is there. Every command
checks it, and stops in a folder with a higher number than it knows,
naming the build that wrote it. The first layout is 1.

## Commands

For the user:

| Command | Does |
| --- | --- |
| `armada` | Opens the screen. In a repo without `.armada/` the screen first offers to set it up, see The screen. |
| `armada version` | Prints which build this is, as Go stamped it: the tag, for a build from a tagged commit, and otherwise the commit's time and hash, with `+dirty` when the checkout had changes that were not committed. `armada --version` says the same. |
| `armada init` | Creates `.armada/` with the roles Armada comes with, and adds it to `.gitignore` unless git ignores it already. `--no-ignore` leaves `.gitignore` as it is, for a repo that checks in some of `.armada/`. Run again it updates the role files, and writes again a default that was deleted, see Updates. It says what it did. |
| `armada role ls` | Lists the roles with their model, tools and description, and for a file that follows a default whether it is unchanged or changed. |
| `armada role edit` | Opens Claude Code in the terminal, in the main checkout, to change, create, rename or remove a role with the user, see Roles. When the session ends Armada reads every role file. It names what is wrong with one, and a role without a description. When a file changed while a voyage is open it says that the agents under way keep the guide they have read, and when the governor's guide changed it says how the governor gets the new one. |
| `armada new [name]` | Creates the voyage: worktree, folder, and the admiral. `--base` and `--branch` override the base and the branch name, which defaults to the voyage's name. Without a name the voyage goes by its id, on the branch `armada/<id>`, until `armada rename`. Text after `--` is the voyage's first letter, to the admiral. More than one word before the `--`, and a `--` with no text after it, are refused. If the admiral does not start, the voyage stays, and Armada says so and that `armada resume <name>` starts it. |
| `armada governor` | Makes sure the governor's session runs, see The governor. In Rex it then shows the governor to the right of the pane it is run in, in place of a voyage shown there, and focuses it; elsewhere it says how to attach. It says when the governor follows an old guide. `--end` ends the session. |
| `armada open <name>` | Shows the voyage in panes to the right of the pane it is run in, as Enter does in the screen, and focuses the admiral. |
| `armada close <name>` | Ends the voyage, see A voyage's life, and says what it did with the worktree. With `--idle` it refuses, changes nothing and names the agents when one has a turn under way or about to start: one that works, one on a permission prompt or another question in the middle of a turn, and one that was told of a letter less than 15 seconds ago, or has one filed as lately that it was not told of. An admiral that has read its letter, or does not run, is not about to start. |
| `armada resume <name>` | Brings a voyage back after a restart, or opens a closed one again, see A voyage's life, and says which agents it restarted. It starts an admiral that never started. In Rex it then shows the voyage, as `armada open` does, unless the governor runs it: the voyage would take the governor's place. |
| `armada rm <name>` | Deletes a closed voyage for good, see A voyage's life. It says what would be lost and asks; `--yes`, or `-y`, skips the question. |
| `armada forget [name]` | Takes a closed voyage off the tree, see A voyage's life. Without a name it lists the forgotten voyages. `--undo <name>` brings one back. |
| `armada status` | Prints the tree, with the governor's line first once the governor has a session or an unread letter, then each worktree of Armada's that no voyage has. `--json` for scripts: the voyages but the forgotten ones, without the governor and those worktrees. There an agent on a permission prompt, or on another question in the middle of a turn, has `"onPrompt": true`. |

For the agents. Inside a voyage's worktree the worktree names the voyage:

| Command | Does |
| --- | --- |
| `armada guide [role]` | Prints a role's guide from its file, followed by how letters are read and written. Without a role it prints the admiral's, followed by the roles it can write to and their descriptions: every role but itself and the governor. The governor's is printed as it is. When the governor's own session asks for the governor's guide, Armada notes which guide it read, see The governor. |
| `armada send <to> <file>` | Files a letter to a role, the admiral or the governor, and tells it so, see Letters. `-` reads the letter from stdin. `--voyage <name>` names the voyage from outside its worktree. It prints the letter's number, where it is and what was done with its reader. If a role does not start or continue, the letter stays in the inbox and Armada says so. A role that is started gets its pane where a tab shows the voyage; continuing closes the pane an agent had, so Armada opens it again in the same place. |
| `armada inbox` | Prints how many unread letters the caller has, and then the letters, each with its number, its writer and where it is, and marks them read, see Letters. With none it says so. |
| `armada rename <name>` | Gives the voyage a name. The branch follows, unless the user chose it with `--branch`: then only the name changes. When the branch would follow and is pushed already, or has a PR, the rename is refused. The voyage's panes get their new labels. The folder and the worktree stay where they are. Armada reads the branch from `voyage.json`, not from git, so the admiral's guide says to change the name and the branch with this command only, and the implementor's and reviewer's guides leave the branch alone. |
| `armada pr [number]` | Records the voyage's pull request, so the tree shows it. Without a number it looks up the branch's PR with `gh`. |
| `armada stop <role>...` | Stops the named agents in the middle of their work, for when the user calls something off. The next letter to one continues the same conversation. A name that is no agent of the voyage is refused, and so are the admiral and the governor: none of those named is stopped then. |
| `armada wait` | Returns when the caller has unread letters, when an agent waits on a permission prompt, or when nobody else is at work, see Letters. |

The governor, in the main checkout, runs `armada guide governor`, `armada
status`, `armada new <name> -- <text>`, `armada close [--idle] <name>`, `armada
resume <name>`, `armada forget`, with and without `--undo`, `armada send
--voyage <name> admiral -` and `armada inbox`.

## State

`.armada/` in the repo's main checkout, ignored by git:

```text
.armada/
  armada.json         # the layout, the defaults offered, and the update not read yet
  governor.json       # the governor's session id and the guide it has read
  locks/              # Armada's own: the governor's lock
  defaults/
    <mark>.md         # every default the repo has been offered, as Armada had it
  roles/
    <role>.md         # a role: settings on top, its guide below
  updates/
    <id>/
      before/         # the role files an update changed, as they were
  voyages/
    <id>/
      voyage.json     # the voyage: name, branch, base, worktree, agents
      plan.md         # the admiral's own: the plan,
      notes.md        # what it writes down along the way,
      summary.md      # and what came of it all, when the course is done
      letters/
        <to>/         # an agent's inbox, the governor's among them
          <number>-<from>.md   # a letter, put here by "armada send"
      locks/          # Armada's own: the locks of the voyage and its agents
  worktrees/
    <id>/             # the voyage's git worktree, where its agents work
```

Armada belongs to one repo and always behaves as if started in its root,
whatever folder or worktree of the repo it is started in: it finds the main
checkout through git (`git rev-parse --git-common-dir`) and uses the
`.armada/` there. Outside a git repository every command but `version`
stops and says so. In a repo without `.armada/` the screen offers to set it
up, `init` does, and the other commands say to run `armada init`.

When `voyage.json` was last written is when the voyage last changed.
Commands write it at the same time, as two agents that send a letter do.
So a command that changes it locks the voyage for a moment, with the file
`locks/voyage` in its folder, reads the record again, and writes only its
own change. A command that starts or continues an agent, or knocks on it,
holds a lock of that agent's for as long as it takes, the file
`locks/agent-<role>`, and the voyage is free meanwhile. The governor's session
has such a lock too, `.armada/locks/governor`. A lock goes with the process,
so nothing is left locked.

`voyage.json` holds the voyage's name, branch, base, worktree, PR number
and whether it is closed and forgotten; the number of its newest letter; and
per agent the session id, the newest letter it has read, the voyage's newest
letter at that time, the newest letter it was told of, and when it was told.
The governor has such an entry too once it gets a letter, without a session
id. What a letter says, who it is from and who it is to is in its file
alone.

The worktree is `.armada/worktrees/<id>`, on the voyage's branch, and
`voyage.json` records the path. Every worktree in that folder is Armada's.
Neither the worktree nor the folder carries the name, so a rename moves
nothing an agent was told about: Claude Code ties a session to the folder
it runs in, and a moved worktree could not be resumed.

The base, what the branch starts from, is the default branch of the remote
`origin` as git knows it (`origin/HEAD`). Where git does not know it, the
base is the remote's copy of the branch the main checkout is on, and in a
repo without a remote that branch itself. `--base` names another.

The branch is the voyage's name, or what `--branch` says. A voyage without
a name starts on `armada/<id>`.

Agents are tracked by session id. A session is started with a name, the
voyage's for the admiral, `<voyage> <role>` for the others and
`<repo> governor` for the governor, but Claude Code retitles it from its
conversation, so names are labels only.

## What Armada relies on

Tried with Claude Code 2.1.347 and Rex on 2026-12-14:

| Need | Command | Seen |
| --- | --- | --- |
| Start a session | `claude --bg -n <name> --model <model> --tools <a,b> -- <prompt>` | Returns an id at once. Tried on 2026-12-15: the session ran on that model and listed only those tools. |
| Keep the settings on resume | `claude --bg --resume <session id> --model <model> --tools <a,b>` | Without the flags the resumed session kept its model and had every tool again; with them it had only those tools. |
| Edit in the main checkout | `--settings '{"worktree":{"bgIsolation":"none"}}'` with `claude --bg`, on start and on resume | Tried on 2026-12-16 with Claude Code 2.1.348, with the Edit tool: without it a session in the main checkout was refused edits, also of a file git ignores; with it the session edited in place. It did not survive `claude rm` and a resume: without the flag edits were refused again. A session started without it and resumed with it edited in place. |
| List and state | `claude agents --json --all` | `working`, `done`, `waiting` with `waitingFor` on a permission prompt, and `idle` with state `blocked` after a turn that ended in a question. The state is Claude Code's summary of the last turn: on 2026-12-15 an admiral that had ended its turn with a question was listed as `idle` with state `working`, so the admiral is working only by its status, and by its tempo in the next row. Seen over two voyages the same day: an idle admiral had state `blocked` after each turn that ended with a question for the user, `working` while it waited for its agents, and `done` at the end. Seen on 2026-12-17 with Claude Code 2.1.351: an admiral whose turn ended on a question for the user was listed as `idle` with state `done`, and its `state.json` said state `done` and tempo `idle`. So a turn that ended on a question has been summed up as `blocked`, `working` and `done`, and the summary decides nothing for an admiral: see When the admiral waits. The governor has no agents to go by, so it is shown as waiting for the user when it is `blocked`, and a question of its that is summed up as `working` or `done` shows as idle. |
| A turn, or between turns | `tempo` in `~/.claude/jobs/<id>/state.json`, or in `jobs/` under `CLAUDE_CONFIG_DIR` when that is set | The list calls a session `busy` in a turn, and also between turns while a background command of its runs, as `armada wait` does for the admiral. Tried on 2026-12-15 with a session that ran `sleep 60` in the background and ended its turn: the list said `busy` from start to end, and the record said `active` in each turn and `idle` between them. Seen on 2026-12-17 with Claude Code 2.1.351, looking every 3 seconds at an admiral with a background command running: in a turn the record said tempo `active`, and after the turn had ended on a question it said tempo `blocked`, and the list `busy` with state `blocked`, until the next turn 85 seconds later. So a busy admiral or governor is in a turn only when its tempo is `active`, and between turns with any other value. The record is Claude Code's own and not made for others to read: when it is missing or says no tempo, a busy admiral is shown as working, as before. |
| The user's connectors | `claude --bg`, with and without `--tools` | Tried on 2026-12-16: both sessions listed the tools of the user's connectors, a ticket system's among them, a few seconds after they started. Not tried: calling one from a session with a `--tools` list, which lacks the built-in tool that loads them. |
| The starter's `PATH` | `PATH=<folder>:$PATH claude --bg ...` | Tried on 2026-12-16: the session's shell had the folder on its `PATH`, so an agent runs the `armada` its starter found. |
| Continue a session | `claude rm <id>`, then `claude --bg --resume <session id> -- <prompt>` | Same id, same conversation. Without `rm` it starts a copy. |
| Continue with a pane attached | The same, then `claude attach <id>` in a new pane | `claude rm` closed the pane, and the tab when it was the only pane. The new pane showed the whole conversation. |
| Merge a new default into a changed role file | `git merge-file -p <ours> <original> <theirs>` | Exits with the number of conflicts, and prints the merged text. Changes on lines next to each other count as a conflict. |
| Hand a running session a prompt | `claude --resume <session id> <prompt>` in a pseudo-terminal | Tried on 2026-12-17 with Claude Code 2.1.351, on a background session of the same folder: it printed "Sent your prompt" after about 3 seconds. A session in the middle of a command read the prompt when the command was done, and went on with its work. An idle one took a turn. Hanging up then ended the command and left the session as it was. Armada takes those words as the sign that it worked, and anything else within 20 seconds as a failure. In a trial of the letters the same day an agent said otherwise of a command under way: the knock moved its `sleep 20`, run in the foreground, to the background and reached it during the command, which went on to its end. That is the agent's account. Not tried: a session attached in a Rex pane, one on a permission prompt, and one whose process Claude Code ended by itself. |
| Stop a session | `claude stop <id>` | Listed only with `--all`, with state `stopped`. A new prompt after `claude rm` continued the conversation. |
| Restart a session | `claude rm <id>`, then `claude --bg --resume <session id>`, with no prompt | Listed again as idle, with its conversation and no new turn. |
| A branch's PR | `gh pr list --head <branch> --state all --json number,state` | An empty list for a branch without one. |
| Whether a session has a process | `claude agents --json --all` | Seen on 2026-12-17 with Claude Code 2.1.351: every session with a process was listed with a `pid` and a `status`, and five that were `done` and had none, with neither. So a session runs when it has a status. |
| After a reboot | `claude agents --json --all`, `claude attach <id>` | Tried on 2026-12-16: sessions that had ended their turn were still listed as `done`, with no status and no process, and attaching showed the whole conversation. One that had been removed came back from its transcript with the restart above. |
| Shared worktree | Sessions started inside one worktree | Both wrote there; `claude rm` left the worktree. |
| Panes | `rex split -b <block> --split=right --ratio <n> --label <label> ... -- claude attach <id>` | Claude Code's own interface in each pane. |
| Find panes | `rex window ls --json`, with `-s <session>` for each session of `rex ls --json` | Tabs and panes with their labels. One call took 0.02 s on 2026-12-17, so the screen makes one at each refresh. |
| Close panes | `rex block close <block>...` | The sessions kept running. |
| Relabel a pane | `rex block rename <block> <label>` | The pane listed under its new label. Tried on 2026-12-15. |
| Who runs a command | `CLAUDE_CODE_SESSION_ID` in the environment | Claude Code sets it to the session's id for the commands a session runs. Who writes a letter, whose inbox is read and which guide the governor has read rest on it. In Claude Code's changelog. |
| Whether Armada is in Rex, and in which pane | `REX_BLOCK` in the environment | Rex sets it to the pane's id in a terminal it opens. In `rex skill show`. |
| Show a pane | `rex focus <block>` | Switched to the pane's tab and focused it. |

A background session started outside a worktree refuses file edits until it
has made a worktree of its own. Starting it inside the voyage's worktree
avoids that. The governor is started outside one, in the main checkout, and
makes small changes there, so it gets the setting that lifts this, on every
start and every resume. No voyage's agent gets it.

`claude --bg` refuses to start in a folder Claude Code does not trust yet,
and says to run `claude` there once. Armada passes that message on. Trust
follows the repo, not the path. Tried on 2026-12-15: a session started in a
worktree of a trusted repo under `.armada/worktrees/`, and in one outside
the repo, without a question, wrote in place, and in the first continued
after `claude rm` under the same id. A new repo below trusted folders was
refused, in its `.claude/worktrees/` too.

Armada never starts a Rex server: it calls `rex` with `--autostart=false`.
`armada send` asks Rex about panes whenever there is a `rex` to ask. The
admiral's session is not in a pane Rex knows, so `rex window ls` fails there
with "requires one session"; Armada then lists the sessions with `rex ls`
and looks in each for the tab that shows the voyage.

What `claude`, `rex` and `gh` print, and Claude Code's `state.json`, is read
leniently: text that is not valid Unicode and a name given twice are let
through. One session's name, cut in the middle of an emoji, must not hide
every session. Armada's own files are read strictly.

## Project

Go: `main.go`, `cmd/` with the commands (cobra), a file for each or for a
few that belong together, and `internal/`:

- `internal/voyage`: voyages, agents, letters and `voyage.json`.
- `internal/governor`: the governor's record, `governor.json`.
- `internal/claude`: the Claude Code commands Armada calls, and their output,
  the knock among them.
- `internal/rex`: the Rex commands Armada calls.
- `internal/git`: worktrees, branches and the checks before removal.
- `internal/gh`: the GitHub CLI command Armada calls.
- `internal/ui`: the screen (Bubble Tea, Lip Gloss).
- `internal/role`: role files, and the ones Armada comes with, embedded.
- `internal/version`: the build's version, from Go's build info.
- `internal/update`: bringing a repo's role files up to a build's defaults,
  and the folder's record, `armada.json`.
- `internal/folder`: the name of the folder a repo keeps its fleet in, the
  ids of what is in it, and paths as they are from the main checkout.
- `internal/atomicfile`: replacing a file in one step.
- `internal/lock`: the locks that have commands take turns.
- `internal/jsonfmt`: the format of the JSON that Armada writes, and the
  lenient reading of what other tools write.
- `internal/fakeclaude`, `internal/fakerex`, `internal/fakegh`: stand-ins
  for tests, and `internal/fake`, which keeps every test from the real
  tools.
- `internal/testkit`: git repos and files for the tests.

Tests exercise Armada against stand-ins for `claude`, `rex` and `gh` put on
`PATH`, and against real git in temporary repos. Each stand-in is the test
binary itself, linked under the tool's name. The Makefile has `check`,
`test`, `cover`, `build`, `demo`, `install-user` (to `~/.local/bin`) and
`upgrade` for the dependencies and tools. `make cover` runs the tests and
fails when they cover less than 93% of the module's statements, the
stand-ins left out. The Go version is marked `UPGRADE_POINT` in `go.mod` and
is raised by hand.

A change is whole only when everything that tells of it is in step: this
spec, `README.md`, the tests, the guides in `internal/role/defaults/` and
the demo's voyages in `example/`. They change in the same commit as the
code. `make check`, `make test` and `make cover` pass before a change is
said to be done.

## Not in version one

- Long-lived seats with their own memory. The governor is long-lived, and
  knows only its guide and its conversation.
- A governor that steers a voyage under way, or gives the user's go to an
  admiral.
- A governor that deletes voyages: `d` is the user's.
- Clearing out old updates and defaults: `.armada/updates/` and
  `.armada/defaults/` only grow, by a few small files per build.
- Changes to the layout of `.armada/`: the layout has a number and every
  command checks it, but no build has had to change the layout yet.
- Beads, or any tracker, in place of the letters.
- Agents that are not Claude Code sessions.
- Claude Code's own messages between sessions in place of letters: they go by
  a name that Claude Code changes, are lost on a session that is gone,
  cannot be sent by a program, and leave no record.
- Voyages from before the letters: their tasks and reports are not read.
- Roles shared between repos, or checked in: `.armada/` is ignored by git.
- A role's effort level, MCP tools or permission mode as settings.
- A setting for where worktrees go.
- A tree pane sized to its content. It gets a fixed share.
- Other terminals than Rex, as something Armada supports.
- Rendering a conversation inside Armada.

## Open questions

What this spec describes is built. Not yet tried for real, and covered by
tests only:

- A governor and an admiral that write to each other. In the trial an admiral
  wrote to a governor that did not run.
- An agent that was in the middle of a turn when the machine went down.
- `armada role edit` with a real Claude Code session.
- `armada governor` from a shell, outside Rex.
- A session on an update that leaves a file waiting, and one in a repo
  with running agents.
- A role file from another repo.

Undecided:

- **A reboot in the middle of a turn:** is the session listed afterwards,
  and as what? Resume restarts only what does not run.
- **Polling:** `armada wait` looks every 3 s, and three looks cost 0.25 s of
  CPU. Is that still fine over an hour, with the screen open as well?

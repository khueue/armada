# Armada spec

The source of truth for what Armada is. It states intent: what is described
here is what gets built. What is undecided is under Open questions, or, for
what is to come, under Known issues and follow-ups.

## Purpose

Armada takes a change to a repo through a few Claude Code agents: an admiral
the user talks to, and the roles the admiral directs: a lookout, a mutineer, a
shipwright, a swabbie, a scribe, a surveyor and a watch to begin with. It
shows every voyage and every agent at a glance, and puts each agent in a pane
of the Rex terminal so the user can watch it work. Beside the voyages sits a
governor, an agent the user talks to about the fleet as a whole, and which
makes a small change itself.

It is one Go binary. The user runs it to see and manage voyages, and so does
the governor, when the user asks. The agents run it to write to each other and
to read their letters.

## Terms

The name is Armada in prose and `armada` as the command.

- **Voyage:** one change to the repo, of code or anything else in it, taken
  as far as the user wants: often from an idea to a merged PR. It has an
  id, a name, a branch, a folder, a worktree and agents of its own.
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
  `.armada/roles/`. A repo starts with the ones Armada comes with, and the
  user edits, adds and removes roles there, see Roles. The admiral is the one
  role every voyage has.
- **Governor:** the one agent of a repo that is no part of a voyage. It stays
  in the main checkout, beside the tree, and its guide is the role file
  `governor.md`. See The governor.
- **Agent:** one role in one voyage, or the governor. It is one Claude Code
  background session, started when first needed.
- **Letter:** what one agent writes another: a file. It says itself what it
  is: work to do, a question, a result, or what stopped its writer. Its
  reader judges. Armada knows who it is from and to, and its number.
- **Inbox:** the letters to one agent, in a folder of its own in the
  voyage's folder.
- **Knock:** how Armada tells an agent that it has a letter, without
  stopping what the agent does.
- **Course:** which roles a voyage's change gets, and in what order. The
  user sets it, or says yes to it with the plan, which ends on it.
- **Melee:** the whole crew of a voyage at work at once, its roles writing to
  each other, see A voyage's life.
- **Yes:** the user's consent, to a plan or to anything else that is asked of
  them.
- **At work**, and **owing a letter:** what an agent is or does, see Letters.
- **Resume:** what brings a voyage back, see A voyage's life. The agents it
  brings back are **restarted**, with no prompt, and so are idle. One that a
  letter brings back is **continued**, with a prompt, and takes a turn.
- **Main checkout:** the folder the repo was cloned to, as against its
  worktrees. `.armada/` is in it, and the governor works there.
- **Tree:** the governor, the voyages and their agents, a line each. The
  **screen**, which `armada` opens, draws it, with the logo, the filter and the
  keys around it, the **web page**, which `armada web` serves, shows it in a
  browser, and `armada status` prints it.

## Rules

1. **The user talks to the admiral,** and to the governor about the fleet. A
   voyage's other agents get their work from the admiral, and write to it and
   to nobody else, except in a melee, when they also write to each other. Their
   panes are for watching. Nothing enforces this: a pane is a real session and
   accepts input.
2. **Claude Code runs the agents.** Armada starts, lists, resumes and removes
   Claude Code background sessions. It has no agent loop of its own, calls no
   model, and renders no conversation.
3. **The terminal draws the panes.** Armada draws the tree of voyages and
   agents. Rex opens the panes, each running `claude attach`, to the right
   of the tree in the same tab. Armada keeps no Rex ids: a pane is labelled
   `<role> · <voyage>`, the role first as it tells a voyage's panes apart
   when the label is cut short, and Armada finds the pane by that label, in
   any Rex session: a pane is Armada's when its label names one of the
   voyages. The governor's pane is labelled `governor · <repo>`. Two repos may
   show a voyage of one name at the same time, in one Rex session or in two:
   their agents' panes are then taken for each other's. `armada send` takes
   the first tab it finds, so a new agent's pane may open in the other repo's
   tab, or not at all when that tab has a pane for the role, and a rename, a
   pause or an archive relabels or closes the panes of both. No session and no
   letter is touched. The governors of two repos in folders of one name are
   mixed up in the same way.
4. **Letters between agents.** Agents write to each other in plain files in
   the voyage's folder. The chain is governor, admiral, roles, both ways.
   In a melee the roles also write to each other. The guides keep all this:
   Armada checks nothing about who writes to whom. An agent needs to know nothing
   about another agent's session, and letters, inboxes and numbers know nothing
   of Claude Code.
5. **One worktree per voyage.** Every agent of a voyage works in the same
   git worktree, which Armada creates and removes. One role changes it at a
   time: the roles whose notes say they change it take turns, as the
   admiral's guide says, and nothing else enforces it. Work that splits is
   two voyages.
6. **Only documented interfaces**, with two exceptions. Armada reads Claude
   Code's and Rex's command output, and the variable in which each says where
   a command runs. The exceptions are two files of Claude Code's own: one
   field of the record it keeps of a session, which tells a turn from the time
   between turns, and the session's transcript, which tells verbose mode when
   a turn started or ended. See What Armada relies on. Where the record does
   not say, Armada goes by the command output alone, and where the transcript
   does not, the time is left out.
7. **Small.** Standard library first, and one binary with no daemon. Nothing
   runs when no `armada` command is running, except the agents themselves.
8. **No course is built in.** Which roles a change gets, and in what order, is
   the user's to say. Armada's code knows by name the admiral, the governor,
   and the files and folders of its own in `.armada/` (see State). It gives no
   role but the first two a part to play: the other roles and the files an
   admiral writes are what the role files say. Armada comes with the admiral,
   roles for it to hand work to, the governor and a course it suggests, and all
   of them are files the user edits. Beside that course Armada knows one way of
   working, the melee. It is words in the guides, and the code knows nothing of
   it.
9. **The governor acts on voyages as wholes, and commands none.** When the
   user asks, it starts, pauses, archives, resumes and forgets voyages, and it
   answers questions about them. It may write to a voyage's admiral, and the
   admiral to it. It writes to no role, stops and renames nothing, and changes
   nothing in a voyage's worktree but by archiving it, and nothing in its
   folder. The changes it makes itself are in the main checkout. It gives no
   yes: the user's yes on a plan goes to the admiral, in the admiral's pane.
   It deletes no voyage: what `armada delete` takes may exist nowhere else, so
   that is the user's, with `d`. Its guide says so, and nothing enforces it.
10. **A new build changes only what Armada wrote.** A role file is the user's
    to change in any way, and an update loses nothing of theirs. It says what
    it did, and offers to go through it. See Updates.
11. **The web page is the user's alone.** The server listens on 127.0.0.1 only
    and its address holds a secret, new at each start. It answers only requests
    for its own host, and acts only on a POST from its own page. The page
    cannot be framed, and runs and loads nothing but what the binary holds. The
    server puts the screen's questions before the same steps, and checks the
    step again when it acts. See The web page.

## A voyage's life

**New.** Armada fetches the base, creates the branch and worktree, writes
`voyage.json`, and starts the admiral in the worktree. The admiral's first
message names the voyage, or says that it has no name yet, names its folder and
says to run `armada guide` and follow it. A text the voyage is started with is
its first letter: from the governor when the governor's session started it, and
otherwise from `user`, also when another Claude session started it. The first
message then names the admiral's inbox too. Without text, the admiral asks the
user what the change is. When the admiral does not start, for one because
Claude Code does not trust the folder, the voyage stays: Armada says that
`armada resume <name>` starts it once the cause is gone.

**From the governor.** A voyage the governor starts is an `armada new` with a
name and a text: the user's words in quotes, as they said them, and what they
pointed at, such as a ticket's id. The letter names the governor as its
writer. The admiral takes the quoted words as the user's own, and the rest as
something to read: never a yes and never a decision. When the user's words
already set the course, the admiral follows it, and still shows the plan for
the user's yes, unless none is needed (see The plan and the course). The user
is not in its pane yet, and the admiral's line in the tree says that it waits
only when no agent works. The governor does not open the voyage and does not
follow it.

**The plan and the course.** There is always a plan, sized to the change: a
few lines in the admiral's pane for a small one, `plan.md` for a large one. It
ends on the course, short: which roles, in what order, and where it ends. The
user gives one yes, on the plan with its course. Until then the voyage is
read-only: the admiral may send any role to read, run or challenge, but no
tracked file, commit or remote system changes, and no file is left behind in
the worktree. Build output that git ignores is fine, and so is naming the
voyage. Until the admiral has shown the plan it ends a turn on a question, on
the plan, or with a role at work. A decision that comes with the yes, "yes,
and call the flag --json", is the user's, and the admiral writes it into the
plan as such.

The user may set the course: "implement it, no review". That settles the
course and not the plan, which is still shown for the yes. No yes is needed
for work that changes nothing, "just have this reviewed", or when the user
says to skip it, "just do it yourself": the admiral still says the plan in its
pane, with the course, and goes on in the same turn. When the plan changes
after the yes, the admiral brings `plan.md` up to date when there is one, as
the roles it sends later read it, says what changed and why, and goes on. It
stops for a new yes when the change touches what the plan lists as decided by
the user, and not for what the user only said yes to. It edits the repo's
files itself only when the user tells it to.

**A melee.** The usual voyage is a line: the admiral hands out the work, and the
roles answer it alone. In a melee the whole crew works at once and writes to each
other. A role takes its result to another role before the admiral, and they
settle between them what they disagree on; what they cannot settle goes to the
admiral with both sides. The user asks for one, in that word or in others, such
as "swarm on it", at the start or at any time later. The admiral never calls one
on its own judgment. It lasts until the user stops it or the voyage ends.

It is talk and nothing else. The yes on the plan, the admiral's questions and
where the voyage ends are as in any voyage, unless the user says otherwise, and
one role changes the worktree at a time. There is no command and no state for it:
the admiral says in its letters that a melee is on, and that it is off. What to
do then is in the guides from the start, the admiral's own and the section on
letters that ends every role's, so nobody reads a guide again when one is called,
and a role the user wrote knows it too. A session started before the guides said
this does not.

**The name.** A voyage without a name gets one from the admiral as soon as
it knows what the voyage is for, with `armada rename`, and before anything
is pushed. The admiral tells the user the name.

**Work.** The admiral writes to a role with `armada send`, and goes on or ends
its turn. Armada tells it when a letter comes for it. It reads the letter,
judges it, and hands out what follows in new letters. A letter that asks for
work points to `plan.md` when there is one, and otherwise holds what it would.
One that asks for a review names the PR or the commits, and the base. A role
that judges a change gets what was asked for and what was decided, and not the
admiral's case for the change or its author's. The shipwright commits on the
voyage's branch, also where the repo's instructions say not to, as the
worktree is the voyage's own: one commit for each part that stands by itself
and passes the checks, so that a reader can review them one at a time. A role
ends on a letter with its result. It writes along the way when something
changes what the admiral would do: a blocker, a question, a finding that
cannot wait, or a plan that turns out wrong. The shipwright then goes on with
what does not depend on the answer. Several letters may be written before any
is answered.

**An open question.** A letter can reach the admiral while its question to the
user is open, and the knock gives it a turn. It deals with the letter and ends
on the question again, so that the user finds it last in the pane. The governor
does the same, and for it the tree depends on it, see The screen.

**A large change.** What the admiral's guide suggests, as kinds of work in
order: finding out how things stand, a plan, a challenge of it, the user's yes
on it, the build, a step back to tidy it, the docs, a review, a try for real
by the admiral, a push and a draft PR, and someone staying with the PR. The
guide names no role: for each kind of work the admiral looks in its list for a
role that does it and goes by that role's `## For the admiral` section, and
where none does, it does without, and says so in the course with the reason.
With the roles Armada comes with, that is the lookout, the mutineer, the
shipwright, the swabbie, the scribe, the surveyor and, where it is turned on,
the watch. A role that changes the worktree says so in its section, in the
same words in each, and the admiral has one such role at work at a time. The
try for real is for what tests cannot show, such as a text an agent follows.
Merging, marking a PR ready, deploying and releasing happen only on the user's
yes.

**Before the plan.** The lookout finds out how the code works now and what
exists already, and judges nothing: it gets the question, not the admiral's
answer.

**After the build.** The swabbie steps back from the change: does it sit right
with the architecture and the patterns of the repo, and can it be tidier
without changing what it does? What it cannot fix in place it reports, and the
admiral, or the user, decides whether the shipwright reworks it. The scribe
brings the docs in step and edits nothing else. Where a repo wants docs in the
same commit as the code, the shipwright writes them and the scribe fills the
gaps in commits of its own. Both commit apart from the shipwright. After fixes,
the admiral sends them again only where the fixes touch what they look at.

**The PR.** The admiral pushes, opens the draft PR, records it with
`armada pr` and sends the watch, which stays with the PR until it is merged or
closed. It writes when CI fails, when a review or a comment comes in, when CI
passes after a failure or a push, and when the PR ends, and changes nothing. A
CI failure goes to the shipwright and the admiral pushes the fix. Review
comments go to the user first. Without a watch, which comes turned off, see
Roles, the admiral sees that CI passes itself. The surveyor reads CI's results
when there is a PR.

**The summary.** When the voyage is done the admiral writes `summary.md` in
the voyage's folder: what was asked for, what the user decided, what changed
and where it is, what was tried and what was not, what is still open and what
is left for the user. It tells the user the same, shorter. `notes.md` is for
what it writes down along the way, and for what the roles say that a later
reader needs.

**Comments.** Armada does not look for PR comments: a watch does, when the
admiral has sent one. When the user or the watch says that some have come in,
the admiral shows the user what it would fix, what it would answer and the
replies. It posts them on the user's yes.

**Pause.** The user pauses a voyage, with `p` in the screen or with `armada
pause`. The admiral runs `armada pause` only when the user asks it to pause the
voyage. `armada pause` stops and removes the sessions of the voyage's agents
and closes the voyage's panes. The admiral's session goes last, after
everything else is done and recorded: when the admiral runs the command,
removing its session ends the command too. The voyage is marked paused before
the first agent is stopped, so that no letter starts one again, and it is open
again when an agent cannot be stopped, but for the admiral: by then the rest is
done, so the voyage stays paused, and the command says what went wrong. When
Claude Code cannot list its sessions, the pause does nothing. Nothing is lost:
the worktree, the branch and the voyage's folder stay as they are. Pausing a
paused voyage runs again, and takes whatever sessions and panes it has left. An
archived voyage has nothing to pause, and is refused.

**Archive.** `armada archive`, and `a` in the tree, take a paused voyage's
worktree, with whatever is in it, and keep its branch and its folder. An open
voyage is refused: pause it first. Before archiving it names what the branch
does not bring back: changes that are not committed, and the files that git
ignores, how many and a few by name, as removing the worktree takes them too.
With neither it says in one line that nothing is lost:

```text
Archive <name>? This goes:
  - changes that are not committed
  - 3 ignored files, such as .env, bin/, node_modules/
Stays: the branch, and the voyage's folder with its letters. Resuming makes
the worktree again from the branch, with what is committed.
```

`--yes`, or `-y`, skips the question, and without an answer it archives
nothing. Archiving first takes whatever sessions and panes the voyage still
has, as one whose admiral could not be stopped at pause has, so that no session
runs in a worktree that is gone. When a session cannot be removed, or in Rex
the panes cannot be closed, it stops, removes nothing and says so. When Claude
Code cannot list its sessions, it does nothing. On a paused voyage whose
worktree is gone already, archiving only marks it archived. No step happens by
itself: pausing never removes a worktree, and nothing archives a voyage that is
done unasked.

**Delete.** `armada delete`, and `d` in the tree, take an archived voyage away
for good: its local branch and its folder, with the plan, the notes, the
summary and the letters. The remote branch and the PR are left alone. A paused
voyage is refused, archive it first, and an open one too, pause it and archive
it first. No step runs the ones before it, and no flag skips one. A voyage
whose branch a checkout is on is refused, with a line that says to switch
first: git deletes no such branch. Before deleting, it names what goes, a line
each, and what stays:

```text
Delete <name> for good? This goes:
  - 2 commits that no other branch or tag has
  - plan.md, notes.md, summary.md
  - 7 letters
Stays: the remote branch and PR #8.
```

What goes is the commits of the branch that no other branch, remote branch or
tag has, the files and folders in the voyage's folder by their names, and how
many letters there are. So a branch merged into another, pushed, or tagged
loses no commits, with a remote or without. A voyage whose worktree is in its
folder, and still there, is refused, as deleting the folder would take the
worktree along. Archiving removes it, so it is there only when it was made
again by hand. The `Stays` line names only what there is: without a remote
branch and a PR it is left out. With nothing to lose the question is one line,
such as `Delete
<name> for good? Nothing is lost. Stays: the remote branch.` `--yes`, or `-y`,
skips the question, and without an answer it deletes nothing.

**Forget.** `armada forget`, and `f` in the tree, take a paused or archived
voyage off the tree and out of `armada status`, and lose nothing: its folder,
its branch, its worktree if it has one, and its PR are as they were, and
`voyage.json` notes that it is forgotten. So a paused voyage stays in the tree,
and an archived one under ARCHIVED, until the user forgets it or deletes it, or
for good. An open voyage is refused: pause it first. `armada forget` without a
name lists the forgotten voyages, and `armada forget --undo <name>` brings one
back to the tree, where its state puts it. A forgotten voyage keeps its name,
which a new voyage cannot take, and `armada archive` and `armada delete` take
it by that name, in that order. Resuming one opens it again, and it is no
longer forgotten.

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
admiral shows as awaiting you when no agent is at work, also with letters
unread (see When the admiral waits), and the other agents as idle. An agent
that owes nothing comes back with its next letter. An admiral that never
started is started, with the first message that `armada new` would have given
it. Resuming a paused or archived voyage opens it again.

After a restart of the Rex server the panes of the voyage on show, or the
governor's, may come back as plain shells under Armada's labels. Armada goes by
the label, so it then opens no new pane and focuses the shell. This was read
and not seen, on 2026-12-25 with Rex server 1.0.1: Rex's docs say that it
restores panes with their labels, and puts a shell where a program cannot
resume, and Rex's own resume rule for `claude` excludes `attach`. The docs say
nothing of panes made with `rex split -- <command>`. The sessions are Claude
Code's and not Rex's, so they should be untouched, which was not tried either.
The way out is to show another voyage or the governor and come back, or to quit
the tree: both close the labelled panes, and the next open makes new ones.

Whenever a voyage's worktree is missing, as an archived one's is, resume makes
it again from the branch, at the path `voyage.json` records, so that Claude
Code finds the sessions' transcripts, which it keeps by the folder a session
ran in. It holds what is committed on the branch. When the branch is gone, or
is checked out elsewhere, such as in the main checkout, resume refuses and
names the cause, and the voyage stays as it was.

**One step at a time.** While one command starts, pauses, resumes, archives,
forgets or deletes a voyage, another that would take a step with it is refused,
also from another terminal or the web page, and says that it can be tried again
when the first is done. It does not wait: a step can take a while, and nothing
would say why. So no agent starts in a worktree that is being removed.

## Letters

**A letter** is a file in the inbox of the one it is to:
`letters/<to>/<number>-<from>.md` in the voyage's folder, such as
`letters/admiral/004-surveyor.md`. The numbers are one count for the whole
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
A letter is refused when it is empty, when it is to a role that has no file or
is turned off, or when the voyage is not open.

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
| Is an idle admiral or governor that runs another build of Claude Code | Restarts it on the build that is installed, and knocks once more, see below. This is the one exception: no letter restarts a session of the user's otherwise |

A role that is started gets its pane where a tab shows the voyage, in whatever
Rex session, and none when no tab does; continuing closes the pane an agent
had, so Armada opens it again in the same place. If a role does not start or
continue, the letter stays in the inbox and `armada send` says so.

When a knock fails, an idle role is stopped and continued with the prompt. A
role that works is left alone, and so are the admiral and the governor, but for
one case. The letter is in the inbox whatever happens, and every guide says to
look there: the roles' also between steps and before they end, the admiral's
and the governor's also when a turn starts and before they end one. Those two
need it most: a letter that comes while one of them does not run or is on a
prompt, or whose knock fails, is not announced again. One that the user wakes
with a message thus reads its letters before it acts on the message.

The one case is a session left up over an update of Claude Code, which hands no
prompt to a session that runs another build. Without more, such an admiral or
governor would hear of no letter until it is restarted. So when the refusal says
that this is why, and the session is idle, Armada restarts it with `claude
respawn` and knocks once more. Its pane stays open and its conversation is
kept, but text that the user had typed there and not sent is lost. One that is
not idle is not restarted, so as not to end what it is doing, and an admiral
whose `armada wait` runs is not idle: that wait tells it of the letter. `armada
send` then says that it runs an older Claude Code, and that the letter waits
until it looks in its inbox or is restarted. The restart is tried once: when it
fails, or the knock after it does, `armada send` says which and why, and the
letter waits. After any other failed knock, such as one that got no answer,
neither is restarted.

Nobody is told twice of the same letter. One session is started or continued by
one command at a time: the others wait, and then look again. So do the commands
that stop or restart agents, `armada stop`, `armada pause` and `armada resume`.
In a voyage that was paused meanwhile nobody is told but the governor, and no
agent is started: the letter waits. One that was told a moment ago and is about
to start, see below, is knocked on, and not stopped, continued or started
again.

Sending interrupts nobody. A role that should read a letter at once is stopped
first, with `armada stop`: the letter then brings it back, at once, as a role
that was stopped is not about to start on what it was told before.

**Running, idle and gone.** A session runs when Claude Code lists it with a
status, which it does as long as the session has a process. One that is listed
without is gone, as a stopped one is. An agent is at work while its session is
busy, also when that is only a background command, and when it is about to
start. It is idle when it runs, is not at work and waits on no permission
prompt. This is what sending and `armada wait` go by. The tree shows what the
session does, so a role that is about to start may show as idle there, see The
screen.

**About to start.** Claude Code takes a moment to list a session as working, so
one may look idle or gone without being so. For 15 seconds after an agent was
told of a letter Armada takes it to be about to start. The same goes for the 15
seconds after a letter was filed that its reader was not told of, as the send
may be at that. A role that was stopped is not about to start on what it was
told before. An admiral that has read the letter, or does not run, is not about
to start either, to the tree and to `armada pause --idle`. An older letter
starts no turn by itself, as after a knock that failed.

**Owing a letter.** A role owes a letter when it has unread letters, whoever
they are from, or has not written to the admiral since it read the newest one
from the admiral, the governor or the user. What roles write to each other
neither makes a debt nor settles one: a role that has only answered another
role still owes the admiral, and one that has sent its result owes nothing for
reading a note from another role. So a role's question that another role reads
and never answers is reported to nobody. One that owes nothing is not thereby
done: any letter to the admiral counts, so it may have written a note along the
way and died. The admiral tells by what the letter says, and its next letter
brings the agent back.

**`armada wait`** is how the admiral hears of trouble, and a second way to
hear of letters. It leaves its caller out and marks nothing read. It looks
every 3 seconds, and returns for one of three reasons. The first line of its
output says which, in the same words each time:

- "You have unread letters: `armada inbox` prints them and marks them read."
  Then who each is from, where it is, and whether its writer is still at work.
- "An agent waits for the user in the middle of a turn: tell the user which."
  Then who, and on what, such as a permission prompt, and the command to wait
  again with, see below. Letters go before this.
- "Nobody is at work: write to those that owe a letter, or go on." No other
  agent of the voyage is at work. Then the roles that owe a letter.

It exits with 0 for all three, as Claude Code shows a background command that
exits with anything else as one that failed. Only an error, such as a caller
that is no agent of a voyage, exits with another code.

A prompt may stand for long, and a plain `armada wait` ends on it at once each
time. `armada wait --past <role>...` does not end on the prompt that a named
role is on when it starts, and counts the role as at work meanwhile, so that it
does not end on "Nobody is at work" either. Once it has seen the role off the
prompt, the role is as any other, and its next prompt ends the wait. It looks
every 3 seconds, so a prompt that follows another faster than that is taken for
the same one. Nothing is stored: a wait that ends on a prompt prints the command
for the next one, with the roles it was already waiting past. A name that is no
other agent of the voyage is refused.

It watches, and tells nobody anything: a role that has not been told of its
letter owes one, and the admiral writes to it. The admiral runs it as a
background command, so Claude Code wakes the admiral when it returns. For a
letter that the admiral is not told of, as above, nothing else does.

**`armada log`** prints a voyage's letters as one conversation, in the order of
their numbers: each whole, under a line with its number, when it was written,
who wrote it, whom it is to and where it is. `--brief` gives one line per
letter, with the start of the letter's first line, up to 80 columns. A tally
ends it: how many each wrote to whom, the most first. The time is that of the
letter's file, as a letter is never changed. With `--follow` it goes on, looks
every 3 seconds and prints new letters as they come. It ends, with the tally,
when the voyage is no longer open, or without it when it is stopped. Anyone may
run it, for a voyage in any state, and it marks nothing read.

## The governor

The governor is the one agent outside the voyages: a Claude Code
background session in the main checkout, which the user talks to beside
the tree. "Start a voyage on ticket 1234" is the kind of thing it is told.
It reads what the user points at, names the voyage, and starts it with
`armada new <name> -- <text>`: the admiral then has a name and the
user's words from its first turn. It answers questions about the fleet
from `armada status`, the voyages' folders and their branches.

It also pauses, archives, resumes and forgets voyages, and only when the user
asks: the ones they name, or the ones that fit a rule they give. "Pause every
voyage that is finished and pushed" is checked voyage by voyage, against the
tree, git and the PR, before any is paused, and the governor then says which
it paused and which it left, and why. What a word of the rule means, such as
"finished", it judges itself, and it says how it read the rule. A pause loses
no work, see A voyage's life, but it cuts off a turn under way. So the
governor pauses by a rule with `armada pause --idle`, which leaves such a
voyage open, see Commands, and without it only what the user named. An admiral
that waits between turns keeps no voyage open, so a pause by a rule may end a
command that it runs in the background, such as one that watches CI.

It archives with no flag of its own: it runs `armada archive <name>` without
`--yes`, which puts the question and archives nothing when no answer comes.
When the question says that nothing is lost, it runs it again with `--yes`.
Otherwise it shows the user what goes, and archives on their yes. For a rule it
pauses with `--idle` first, and then says what it paused, what it archived and
what it left.

It writes to a voyage's admiral with `armada send --voyage <name> admiral -`,
and an admiral to it with `armada send governor -`. What it writes and what it
does with an admiral's letter is its own judgment. What it leaves alone is in
rule 9: no second layer stands between the user and what changes the repo.
After starting a voyage, or resuming one, the governor stays where it is,
beside the tree: the voyage shows in the tree, and its admiral's line says when
it waits for the user, so several voyages can be started in one breath.

**Its own changes.** The governor may change the repo itself when the user
asks, in the main checkout. How it goes about it is its judgment, loosely
guided: a small change it makes straight away, and for one that looks like more
it offers a voyage first, then a branch, and waits for the answer. It leaves
its change uncommitted and says what it changed. It commits when the user asks,
on the branch the checkout is on, and pushes or opens a PR only when the user
says so. The user's own uncommitted changes it does not touch, and when git
refuses something it stops and says so. Such a change is plain git: Armada does
not record it, and the tree does not show it. For work on the roles and settings
its guide points the user to `s`, see Settings under Roles. A small change there
that it is asked for, such as turning a role on, it still makes, and checks with
`armada role ls`.

Where git does not know `origin/HEAD`, the governor names a voyage's base
itself while the main checkout is on another branch than the default one: the
base would come from that branch, see State.

Armada knows no ticket system, and no other place a change comes from.
The governor reads a ticket with whatever tools its session has, the
user's connectors among them, which is why its file names no tools. What
a repo wants it to know, such as how voyages are named there, goes in
that repo's `governor.md`.

Its session's id is in `.armada/internal/governor.json`. The session starts the
first time the governor is opened, and is told to run `armada guide governor`.
One that has no process, as after a restart, shows as stopped, whether Claude
Code still lists it or not, and opening the governor brings it back from its
transcript, idle and with its conversation. Pausing it, with `p` on its line or
`armada governor --pause`, stops the session, closes its pane and keeps the
record, so that opening it brings the same conversation back. Ending it, with
`d` on its line or `armada governor --end`, removes the session, closes its
pane and removes the record: the next governor is a new session that knows only
its guide. That is how a conversation grown long is left behind. As a voyage is
paused before it is deleted, a governor whose session runs is paused before it
is ended: ending one that runs is refused. One command at a time starts the
session, pauses it, brings it back, ends it or tells it of a letter: the others
wait, and then look again.

**An old guide.** The governor outlives new builds and edits of its role file,
and follows the guide it has read. `governor.json` holds a hash of that guide:
the start of the SHA-256 of what `armada guide governor` printed, twelve
characters. It is noted when the session starts, and again each time the
session itself runs the command, which Armada sees as it sees who writes a
letter: anyone else who reads the guide, the user in a shell among them,
changes nothing. When the file gives another guide than the one noted, the
governor's line says `old guide`, in the tree and in `armada status`, and
`armada governor` says what to do. Told to run `armada guide governor` again,
the governor follows the new guide and keeps its conversation. Ending its
session gives a new governor on the new guide. A governor from before the note
has none, and nothing is said of it. A voyage's agents are not followed this
way.

## The screen

Every voyage of the repo, in one tree, with its agents and their states.
Several voyages are usually under way at once, and the tree is how the user
gets to the one they want. Over the tree stands Armada's name in three lines
of box-drawing characters, the FIGlet font Tmplr, in the sea's blues, lighter
at the top. In its top left, before the stem of the d, is the build's version:
a tag, or a commit's short hash, with a `+` when the checkout had changes that
were not committed. One too long for the room there is cut. Under the logo
stands the repo's name, in a light yellow after a dim `repo: `, and then the
filter's line over the tree:

```text
d4213a5   ┓
┏┓┏┓┏┳┓┏┓┏┫┏┓
┗┻┛ ┛┗┗┗┻┗┻┗┻
repo: infra

  governor         ○ idle

/ filter

TODAY
  api/pagination
  ├─ admiral       ◆ awaiting you  ✉ 1
  ├─ mutineer      ■ stopped
  └─ shipwright    ○ idle

▸ api/rate-limit      PR #128
  ├─ admiral       ○ idle
  ├─ mutineer      ○ idle
  ├─ shipwright    ○ idle
  ├─ swabbie       ○ idle
  ├─ scribe        ○ idle
  ├─ surveyor      ○ idle
  └─ watch         ● working  12m

  docs-install-guide
  └─ admiral       ◆ awaiting you

OLDER
  ci/go-cache         paused

ARCHIVED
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
`▸`, and one whose panes the user closed has not. The screen asks Rex at each
refresh and after each action. When Rex fails, or does not answer within a
second, nothing has the `▸`, and the tree is drawn and refreshed all the same.
`armada status` has neither the `▸` nor the two columns.

The tree has three sections. **TODAY** holds the open and paused voyages that
changed today, and **OLDER** the other open and paused ones. A voyage changes
when it is created or renamed, when a letter is sent or read or an agent told
of one, when `armada pr` is run on it, and when it is paused, resumed,
forgotten or brought back. In these two, voyages are sorted by name, so the
ones that share a prefix before a `/` sit together, and an empty line parts
them. A voyage's line shows its full name. A paused voyage has no heading of
its own: it stays in its place, as one line with its name and `paused` where a
pull request would stand, and nothing else, neither its agents nor its PR.

**ARCHIVED** comes last, with the archived voyages, the one that changed last
first: mostly the one archived last. An archived voyage is one dim line with
its PR and without its agents; Enter on one resumes it. More than nine of them
fold into their heading, which says how many they are, such as `ARCHIVED (14)`.
Enter on it shows them, and Enter again folds them. The screen starts with them
folded, a filter shows those it lets through, and `armada status` shows them
all. A forgotten voyage is in no section, see A voyage's life.

A section without voyages is not shown. A heading cannot be selected, but
for the one of archived voyages that fold.

Over the sections stands the governor's line, with its state in the agents'
column: not started before its first session, and then working, idle, awaiting
you or stopped. It has no agents to go by, so between turns it is idle, unless
Claude Code says that its last turn ended with a question: one that Claude Code
sums up otherwise shows as idle. It reads `governor`, in lower case as the
roles are, and stands where a voyage's name does, bold as one is. After its
state it says `old guide` when the governor follows one, see The governor, and
then shows its unread letters, as an agent's line does. Enter on it shows the
governor beside the tree, where a voyage would be shown, and starts its session
or brings it back when it does not run. `g` does the same from anywhere in the
tree. `p` on it pauses the governor and `d` ends a paused one's session, see
The governor, each after a question; `p` on a paused governor, and `d` on one
that runs, ask nothing, and the line under the tree says why. `c` copies the
path of the main checkout, see below, and `a` and `f` do nothing. The tree
opens with the first voyage selected, and with the governor when there is no
voyage.

The filter's line stands under the governor's, over the voyages, as it filters
them and not the governor. `/` starts the filter, and the tree follows every
key typed. It keeps the voyages whose name holds the filter's letters in their
order, though not side by side, in either case: `apr` finds `api/rate-limit`.
A pull request is found by a piece of it as it stands: `128`. A space parts
the text, and each part must be found: `apr 128`. The voyages kept have all
their agents and keep their order, and the line says how many are left:
`/ api  2 of 4`. When none is left the tree says so. While the filter is typed
the letters are text, so only up and down move, as on the tree, and right and
left do nothing; Enter keeps the filter and gives the keys back to the tree,
and Esc clears it, also a kept one, see The keys below. A refresh keeps the
filter. A voyage started with `n` that the filter would hide takes the filter
away, so it is shown. The governor's line stays whatever the filter says.
`armada status` has no filter.

- **Agent states:** what the session does, and nothing about what was asked of
  it. Working (the admiral and the governor only while they take a turn;
  another agent also while a background command of its runs), idle (between
  turns), awaiting you (a permission prompt; for the admiral see When the
  admiral waits below, and for the governor above), stopped (the session is
  gone or was stopped: the next letter or `armada resume` brings a role back).
  A working role's line also says for how long: since it was last told of a
  letter.
- **Unread letters:** `✉` and how many, last on the line of an agent that
  has any, and on the governor's.
- The admiral comes first, then the other agents in the order they got their
  first letter. A role without an agent in the voyage has no line, unless a
  letter waits for it: then it shows as not started.
- Each state has a sign before it, so the states are told apart without their
  colours: `●` working, `○` idle or not started, `◆` awaiting you, `■`
  stopped. An agent that waits for the user stands out by colour too. The
  voyage's own line has no sign for it.
- The agents hang off their voyage by dim lines, and an empty line parts
  two voyages, unless both are archived. The screen keeps one column of
  margin, and the selected line is a grey bar from one edge of the pane to
  the other, on which the states keep their colours.

**When the admiral waits.** An admiral that runs, and is on no permission
prompt, shows one of three states:

| The voyage | The admiral shows |
| --- | --- |
| The admiral is in a turn | `● working` |
| A role of the voyage is at work | `○ idle` |
| Otherwise | `◆ awaiting you` |

So its `◆` says that no agent of the voyage is in a turn or at work, and that
it is the user's move: to answer, to say what comes next, or to pause a voyage
that is done. A command that the admiral itself runs in the background does
not count as work, though the admiral takes a turn when it ends.

At work is what it is to `armada wait`, see Letters. An admiral that is about
to start, see there too, is idle. With an unread letter older than that the
line has both the `◆` and the `✉`. A role on a permission prompt is not at
work, so with no other at work both it and the admiral wait for the user.

What the rule does not show is a question that the admiral asks while a role
works: the `◆` comes when the role is done.

A watch, see The PR under A voyage's life, waits on a background command of
its own, so it is at work for as long as it waits for its PR, which may be
days. All that time the admiral shows `○ idle`, `armada wait` never ends on
"Nobody is at work", and `armada pause --idle` refuses, naming the watch.
That is so on purpose: the voyage is not done while its PR is watched.
`armada stop watch` ends the watch, and a merged or closed PR ends it by
itself.

Enter shows the selected voyage beside the tree, in the same tab, and focuses
the selected agent's pane. A voyage that is paused or archived, or whose
admiral or an agent that owes a letter does not run, is resumed first, as
`armada resume` does, and then shown. Enter asks nothing, also on an archived
voyage: making the worktree again loses nothing. While it works, the line under
the tree says "Opening <name>…", or "Resuming <name>…" when the voyage is
resumed first, as that takes seconds. An agent that could not be brought back,
as one whose role is turned off or gone, does not keep the voyage from being
shown: the line says which and why. Only when the resume fails altogether, as
without the voyage's branch, or leaves no agent with a session to show, is the
voyage not shown, and what is beside the tree stays. Enter is no action: it
runs beside one, so that a voyage can be shown while another is paused, and
both are then said, a line each. On a voyage whose agents run it only shows
them:

```text
┌─────────────┬────────────────────┬──────────────┐
│ armada tree │ admiral            │ mutineer     │
│             │                    ├──────────────┤
│ ▸ voyage a  │                    │ surveyor     │
│   voyage b  │                    │              │
└─────────────┴────────────────────┴──────────────┘
```

The screen keeps a fifth of its pane when the first pane opens, and the border
is the user's to drag from there. It fits whatever width it has: a line that is
too long is cut with an ellipsis, and the keys and messages under the tree
wrap. A tree taller than its pane scrolls to the selection, and to the lines
under it that are its own, as a voyage's details in verbose mode: the voyages
do, under the governor's line and the filter, which stay where they are. In a
pane too low for those and a voyage's line, the governor's line scrolls with
the voyages, under the filter. The admiral has the left of the rest, and the
other agents share the right, top to bottom. One voyage is shown at a time:
Enter on another voyage closes the panes of the one shown and opens the new
one's. The governor takes a voyage's place in the same way, in one pane, and a
voyage takes the governor's. A pane is a view of a session, so closing it stops
nothing, and opening it again shows the whole conversation. Only panes Armada
labelled are closed: the user's own panes in the tab are left alone. Armada
goes by the label alone, so a pane that has one is closed also when Armada
itself runs in it. On a voyage's line Enter focuses the admiral, and on an
agent's line, which right steps onto, that agent.

`c` copies the absolute path of the voyage's worktree, or on the governor's
line of the main checkout, and the line under the tree says `Copied <path>`. It
asks the terminal to, with OSC 52, in Rex and outside it, and cannot know
whether the terminal did. On an archived voyage, which has no worktree, it
says so and copies nothing. On the heading of the archived voyages it does
nothing.

While Enter on a voyage opens something, Enter on a voyage does nothing more.
What `c` has to say while an action runs stands under the line that names the
action, until the action ends.

**The keys.** Enter and `c` act as above, `/` filters, `n` starts a voyage, `p`
pauses the selected one, `a` archives it, `f` forgets it, `d` deletes it, `g`
opens the governor, `s` changes the roles and settings with Claude, `?` lists
the keys with what each does, `v` turns verbose mode on and off, `q` or Esc
quits.

Up and down (or `k` and `j`) move over the governor's line, the voyages' and
the heading of archived voyages that fold, and pass over the agents' lines as
over the headings. Right (or `l`) on a voyage's line steps into the voyage,
onto its first agent's line, and left (or `h`) on an agent's line steps back
out onto its voyage's. On other lines they do nothing, as on a voyage's line
with no agents' lines under it: a paused or archived voyage's. On an agent's
line up and down move over the agents of its voyage and stay among them: up on
the first and down on the last do nothing, and only left steps out. So right
and left change between the voyages and a voyage's agents, and up and down
never do. Only right steps into a voyage: a refresh keeps the selection on an
agent's line, but neither a refresh, a filter nor a new voyage puts it on one.
On an agent's line `c`, `p`, `a`, `f` and `d` act on its voyage.

Under the tree the keys stand in three groups, a line each, with a label in
front:

- `nav:` for getting around, `↑↓←→ move` for all four arrows, `s settings`,
  `? keys`, `v verbose` and quitting.
- `governor:` for the governor's keys,
  `g open · c path · p pause · d end`, when the tree has a governor.
- `voyage:` for the voyages', in the order of their lives, with deleting last.

They start in one column, after the longest label, and a group that is too long
for the pane wraps within itself, under its first key. While the screen has
news of an update, `s` goes through it with Claude, and Esc puts it away, see
Updates.

`s` opens the session on the settings in the screen's terminal, see Settings
under Roles. It works whenever no action is under way and no pane is opening,
with news and without. In Rex the session runs in the tree's own pane, which is
a fifth of the width when others stand beside it. So `s` first closes the panes
beside the tree, as quitting does. The agents keep running, and Enter shows them
again. When the panes cannot be closed, the session does not open and the line
under the tree says why. Nor does anything open beside the tree while the
settings do: until the session has ended, Enter on a voyage or an agent does
nothing, and neither do the keys that start an action.

`n` starts a voyage at once, from the default base, without a name and with no
letter for the admiral: it asks for nothing, as the admiral names the voyage
when the user has said what it is for. A voyage is given a name from the start
with `armada new <name>`. In Rex a new voyage is shown at once, as Enter would
show it, with the admiral's pane focused; so is a resumed one.

These ask first, and only `y` goes ahead:

- `p`: "Pause <name>? Its agents stop."
- `a` and `d`: the questions that `armada archive` and `armada delete` put.
- `f`: "Forget <name>? It leaves the tree, and nothing is deleted: armada
  forget --undo brings it back." Forgetting loses nothing, but a voyage that
  leaves the tree by a slip of the key is hard to see.

A key on a voyage in the wrong state, such as `p` on an archived one, asks
nothing: the line under the tree says which step comes first.

One action runs at a time; the line under the tree says what is under way, and
then how it went, with `✓` in front when it went well and `✗` when it did not,
and an empty line before the keys. Esc takes that line away, before it clears
a filter, hides the news or quits, and while the line is there the keys say
`esc clear` and `q quit`.

Quitting closes the agents' panes beside the tree, the governor's too, as they
belong to it, and stops no session. Panes that `armada open` made from a shell
stay until the user closes them.

With `?` the lines of keys under the tree become a list, a line or a few per
key, of what it does, whether it asks first and what is kept. Enter, `c`, `p`
and `d` are explained for the selected line, as they do other things on the
governor, and Enter on the heading of archived voyages. `?` again brings the
short lines back. The tree takes the room first, as it does with those, and the
list gets what is left: cut where it ends, with a last line `…` that says so,
or, when that leaves no line of it, the short lines in its place.

`?` and `v` turn on and off one thing each, and neither changes the other. Only
its own key turns one off: Esc does as it does without them, clearing a filter,
putting news away or quitting. The screen starts as it was left: each press
writes both to `internal/screen.json`, for the repo. The screen reads it when
it starts, and again after a session that `s` opened, which may have changed
it. A screen left open while `armada settings` runs in a shell keeps its
switches, and its next `?` or `v` writes over what the session set. A file that
is missing or does not read means both are off. When it cannot be written the
line under the tree says so, and the key has worked all the same, until the
screen quits. In a repo without `.armada/` the two do nothing.

`v` is verbose mode: the details of the voyages and the agents. Each voyage
gets dim lines under its own, before its agents, and each agent says how long
it has been in its state:

```
  step-back        PR #8
  │  261218-132328 · 3 days old · PR merged, checks pass
  │  2 files not committed · 1 commit not pushed
  ├─ admiral       ◆ awaiting you   2h00m
  └─ shipwright    ■ stopped        5m
```

The first line is the voyage's id, which names its folder
`.armada/voyages/<id>/`, its age, from the time in its id, and its pull
request's state, draft, open, merged or closed, with its checks: pass, fail or
running. The second is what its worktree holds that is not committed, and how
many of its commits no remote has: ahead of its upstream, or, without one, not
on any remote, also when another local branch or a tag has them, and nothing in
a repo without a remote, where that would be the whole history. That is not
what delete counts: it counts what no other branch, remote branch or tag has.
With nothing of either it reads `clean, all pushed`. A branch that was never
committed on has no commit missing from a remote either, as it still stands on
its base, so there the line says `no commits yet` in place of `all pushed`:
what its worktree holds is all there is of the voyage's work, and archiving
would lose it. What is not known is left out, never guessed and never an error:
a voyage without a pull request has no PR part, an archived one no second line,
and the PR part waits for `gh`'s answer, and stays out when `gh` is missing or
fails. An agent's time in its state counts from when the screen saw the state
change. For an agent the screen finds in its state when it starts, the
transcript says it where it can: for one between turns, from the end of its
last turn; for one in a turn, from its last prompt, or for a role at work from
when it was told of its letter. A stopped agent shows its time once the screen
has seen it stop. Without verbose mode only a role at work says for how long.
The governor gets its time in its state and nothing more. The detail lines
cannot be selected, and the filter works as without it. A screen that was left
in verbose mode asks for the details with its first load, as `v` does. `armada
status` never shows them, nor the list of keys.

Verbose mode costs the refresh nothing it waits for, and nothing at all
while it is off. It asks only about the voyages whose lines are shown, not
those folded away or filtered out; one that comes into view is asked about
at the next refresh. Each refresh asks, off the screen's thread, for one
`git status` per voyage with a worktree, without git's optional locks, so an
agent's `git add` or `git commit` there does not fail on the index's lock.
`gh` is asked once per pull request, and again about once a minute until it
is merged or closed. A transcript is looked into once for each agent found
in its state at the start. git is given up after 10 seconds and `gh` after
20, and asked again in their time. Until an answer comes, the screen shows
the last one, or nothing.

The tree refreshes from `claude agents --json` and the voyages' files every 3
seconds, in Rex also from its list of panes, and keeps the selection on the
same agent. For a session that the list calls busy it also reads Claude Code's
record of the session, which says whether the session takes a turn or sits
between turns with a background command running.

**A first run.** In a repo without `.armada/` the screen shows no tree. It
lists what setting up does: it makes the folder, writes a file for each role
that Armada comes with, by name, and has git ignore the folder by a
`.gitignore` inside it. Nothing else in the repo changes. Enter sets it up as
`armada init` does, and the tree follows at once, with a line on what to do
next: `n` starts a voyage, `g` opens the governor and `s` changes the roles and
settings. `armada init` ends on the same, naming `armada settings` for `s`.
Nothing more is asked and no session is started, so a new user is in the tree
after one key. `q` or Esc quits with nothing written.

**A new build.** The screen keeps running the build it was started from,
while the agents it starts run whatever `armada` is on their `PATH`. When
the file it runs from changes, as after an install, the screen says so in
a line over the keys, until it is quit and started again.

Armada is made for Rex, and Rex is what its users are told to run it in.
Outside Rex it still starts, as a fallback nobody is promised: there are no
panes, Enter attaches the terminal to the selected agent, or to the governor,
with `claude attach`, and leaving the session returns to the tree. A voyage
that Enter resumes there is not attached: Enter again does that. When an agent
could not be brought back it would not be the next time either, so Enter then
attaches to the selected agent, or to the admiral when the selected one is the
one that could not be brought back, if that ran before, and what went wrong is
said when the session is left.

## The web page

`armada web` serves the tree as a page for the browser, made to be easy on the
eyes. It is a second view of the same fleet: the sections, their order, the
states with their signs, the filter and the keys that move are the screen's,
see The screen. This section says what differs.

**The server** runs in the foreground, for as long as the command does, and
Ctrl-C ends it. It takes a free port, prints the page's whole address and opens
no browser, as other users of the machine can see what a program is started
with. What this build did to the folder it says there too, once, and not on the
page. In a repo without `.armada/` it fails, and says to run `armada init`. It
works out all that the page shows; the page only draws it, and keeps the cursor
and what is folded.

**The look.** Names and running text are in a serif font that the system has:
the binary holds no font and the page fetches none, so it looks a little
different from one system to the next. Only code, commands, keys and the build's
version are in a monospaced font. The page is light or dark as the system is.

**Refreshing.** The page asks for the tree about every 3 seconds. All tabs
share one load of the fleet, and nothing is loaded while no page asks. A tab
that is hidden asks nothing. When a load fails, the page shows why in place of
the tree. When the server is gone it says so and stops asking for good: another
program may have the port by then. When a new build is installed, the page says
over the tree that the server is to be ended and started again.

**An agent that waits for the user** has the command `claude attach <id>` on
the page, to copy. The page shows no conversation and cannot talk to an agent.

**Acting.** `n`, `p`, `a`, `f` and `d` do what they do in the screen, with the
same questions first, and each has a button, which is there only when the
selected voyage can take the step. The server puts the question, works it out
again on the yes, and asks again when it has changed, as when an agent has
written a file since. The page names a voyage by its id, so a rename in between
does no harm. The server runs one action at a time: a second one, also from
another tab, is refused with a line that says what is under way. Ctrl-C waits
for the one under way, and a second Ctrl-C does not. The screen may be open
too, and so may a shell: see One step at a time under A voyage's life. What the
server starts runs away from its terminal, so that Ctrl-C does not end it
halfway. So `git` cannot ask for a password there, and fails instead.

`r` resumes a paused or archived voyage, or one with agents to bring back, and
asks nothing. Any other voyage is refused. In the screen that is a part of
Enter. `c` copies the path of the worktree, or on the governor's line of the main
checkout, with the browser's clipboard.

A click selects a line, and a double click on a voyage's or an agent's shows
its letters, as Enter does. Opening the letters puts the focus in them: the
arrows, `j` and `k` then scroll the letters, and the selection stays on the
voyage being read, so that `p` or `a` acts on that one. Esc, which closes them,
or a click on the tree goes back to moving there. Esc takes one thing away at a
time: the line on how the last action went, then the letters, then the filter.
It ends nothing, and there is no `q`: closing the tab is enough, and leaves the
server running.

A button that is clicked does not keep the focus, so Enter shows the letters after
it too.

A question has a button for yes, with `y`, and one for no, which names Esc. Any
other key is a no too, as in the screen. The button does not name `n`, which
without a question starts a voyage: pressed once too often it would do that.

The page opens no panes, and ending the server closes none. Pausing and
archiving close the voyage's panes, as the commands do.

**Enter shows letters.** This is the largest difference from the screen, where
Enter opens the agents. On a voyage it shows all of its letters beside the
tree, in the order they were written, and on an agent those to and from it. It
opens at the newest one, and new ones come under it. They are formatted from
their Markdown. Reading them here marks none read, resumes nothing and starts
nobody.

A letter is text that an agent wrote and that may quote anything, so HTML in it
never reaches the page as HTML, nor does a `javascript:` link. Only links to
the web and to mail addresses stay links, and open in a tab of their own. An
image is not loaded: it becomes a link to it.

The governor's letters stand with the voyages they are about, so Enter on its
line shows none and says so. In a narrow window the letters stand in place of
the tree. The line with the buttons, the questions and how the last action went
stays under them. The page acts only while that line is in sight, and takes a
yes only to a question that is. Starting a voyage closes the letters, as the
new one is selected.

**Not on the page:** verbose mode, the list of keys that `?` opens, the mark of
what stands beside the tree, the settings, and opening, pausing and ending the
governor. The governor's line and its state are there to look at, and `p` and
`d` do nothing on it: `armada governor`, with `--pause` or `--end`, does that
from a shell. The page names `armada governor` and `armada settings`. It neither
reads nor writes `screen.json`.

**Protection.** Any website open in the browser can send requests to a server
on the same machine, and so can the machine's other users. Beside what rule 11
says:

- No GET changes anything, as another site can cause one with an image.
- Names and errors are escaped, as agents and branches choose them.
- The page sends no referrer, which would give the secret away, and the browser
  is told to store no copy of it.

A program that runs as the user is not kept out: it can run `armada` itself.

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
- **`enabled`:** `true` or `false`. Without it the role is on. A role that is
  off is left out, see Turning a role off below. Any other value is an error
  that names the file and the line, and so is the line in `admiral.md` or
  `governor.md`, which cannot be turned off.
- **`default`:** Armada's own line, in a file that started as one of its
  defaults: the mark of that default, by which a new build updates the
  file, see Updates. A file without it is the user's alone.
- **The rest** is the role's guide: what `armada guide <role>` prints, before
  what Armada adds.
- **`## For the admiral`:** an optional section of the guide, from that
  heading to the next of its level or above. It is not the role's guide but
  what the admiral is told of working with the role: when to send it, what a
  letter to it holds, what to do with its result. Armada takes it out of what
  `armada guide <role>` prints, and puts it under the role's line in the
  admiral's list, see The guide below. It is written to the admiral and names
  no other role, and `admiral.md` names none either, so that a role is usually
  added or removed with its own file alone.

The settings are optional, and a file without the `---` lines is all guide. A
settings line that starts with `#` is a comment. A line that is not `name:
value`, or a setting Armada does not know, is an error that names the file and
the line, and for the second the settings there are. They are one list in the
code, `Settings` in `internal/role`, each with what it does: the reading of a
file, that error and the session on the settings all go by it. A role's name is
its file's: lower case letters, digits and `-`.

The files are the roles: Armada has no others. A set-up writes nine files: the
admiral's, those of the seven roles it directs, which are lookout, mutineer,
scribe, shipwright, surveyor, swabbie and watch, and the governor's. Each has
its `model` line commented out with a `#`, so they run on the user's default
until the user removes the `#`, and the seven have an `enabled` line: `true`
for all but the watch, which comes turned off with `enabled: false`. From then
on the files are the user's. A file that is removed is a role that is gone,
and without `admiral.md` no voyage starts. `armada init` writes a deleted one
again, as that is asking for it. Asked for a role that has no file, Armada
says so: for one it comes with, that `armada init` writes it again, and for
any other, the roles there are.

**Turning a role off.** `enabled: false` keeps a role's file and leaves the
role out, as if the file were missing: the admiral's list only names it as
turned off, see The guide, `armada send` to it is refused with the file whose
`enabled: true` turns it on, and nothing starts or continues its agent, so
`armada resume` leaves it stopped and names it as for a role that is gone. Its
guide still prints, and `armada role ls` still lists it. An agent of the role
that works when it is turned off is not stopped: it ends its turn, and its
letters to the admiral arrive. Armada keeps nothing more of it: the file is
read when an agent would start or continue.

`governor.md` is the governor's guide. It is a role file in its form, and may
name a model and tools, but it is no role of a voyage: it gets no work from an
admiral, and the admiral's list leaves it out. Without it the governor does
not start, and Armada says that `armada init` writes it again. Armada uses
nothing from `~/.claude/agents/` and no skill.

A change to a role's file counts from the next time Armada starts or continues
the role's agent: its model and tools are given every time it is started,
restarted or continued, and a new guide is read by an agent that starts. An
agent that has read its guide keeps it.

**The guide.** An agent's first message tells it to run `armada guide`, the
admiral, or `armada guide <role>`, and to follow it. The admiral's ends with a
list Armada adds, of every other role with its description, and under it the
role's `## For the admiral` section when it has one, so a new role is known to
the admiral without an edit to the admiral's file. A role turned off is not
among them: a line after them names the roles turned off, sorted, and there is
no such line when none is. When no role is on, the list says so in place of
its head, and only that line follows. Where a description and a section do not
settle whether a role fits the work, or what it will not do, the admiral reads
the role's guide with `armada guide <role>` before it writes to it. Every
guide but the admiral's and the governor's, which have their own, ends with
how letters are read and written, and what a role does in a melee, which Armada
adds too: so a role the user writes knows it. The guides Armada comes with are in
`internal/role/defaults/`, and that section in `internal/role/letters.md`.

They share one shape: who the agent is, then what it does and what it does
not, unless told otherwise. All of them say to write letters in plain English,
to open with what the letter is and what its writer needs from the reader, and
to leave out what the reader does not need and nothing that they do. What the
user says goes before any guide. A letter from the admiral goes before its
agent's guide, and the admiral needs the user's yes to have an agent do what
that guide says not to. The rest is left to the agent's judgment: a guide
holds what matters to the user and what Claude cannot know by itself, such as
Armada's commands, which the admiral's and the governor's guides explain at
the end. Those two also keep track of open questions, and try to get them all
answered.

**Settings.** One session changes, with the user, everything that Armada lets
them choose, so that nothing needs an edit by hand. `s` in the screen and
`armada settings` open it: Claude Code in the terminal, in the main checkout. Its
brief, in `cmd/settings.go`, holds all there is to change and how:

- The role files: each setting, the guide and its `## For the admiral` section;
  a role that is new, renamed or removed; a changed role put back to its default,
  or a deleted default brought back, from the default that this build keeps; and
  a file taken out of the updates, by its `default:` line.
- Whether the roles are shared, on and off, see State.
- The screen's switches, in `internal/screen.json`.
- What a new build changed or left waiting, see The news under Updates.
- What is not Armada's to set, and where Claude Code has it: the model of a role
  without a `model` line, how hard an agent thinks, permissions and MCP tools.

A session begins with the news, when there is any, and then asks what the user
wants to change. It changes a role file only with the user's yes. It may write
the files in `roles/`, `.armada/.gitignore`, `internal/screen.json` and the line
for `.armada/` in the repo's own `.gitignore`, and nothing else: that is what it
is told, and no fence holds it. The user commits, unless they ask it to.

For a role that is new, renamed, removed or has another purpose, it settles with
the user how the rest follows before it finishes: where in the work the role
comes, and the rest of what its `## For the admiral` section says, and that no
guide names another role. Where two roles overlap, their guides and descriptions
say which does what. It shows each change to `admiral.md` first.

The folder is updated before the session opens, see One pass. An update that
fails, or a role file that does not read, does not keep it from opening: the
brief tells of it. Only a folder that this build cannot use does.

When it ends, Armada reads every role file. It says what is wrong with one, names
a role without a description, and, when a file changed while a voyage is open,
says that the agents under way keep the guide they have read. The news is read
when the session ended without an error, and what still waits is shown. All this
is the same from the screen and from the command. The command also lists the
roles, and says so when the governor follows an old guide: the tree shows both.

**Permissions.** Every agent starts in the user's default permission mode,
with its role's tool list as the fence: the lookout, mutineer, surveyor and
watch Armada comes with have no Edit or Write. An agent that stops on a prompt
shows it in its pane, and the tree shows it. The guides' rules against
changing live systems are not enforced. The tool list covers Claude Code's
built-in tools only: an agent still has the user's MCP tools, and one with
Bash can write files whatever the list says. The governor has no tool list,
and is let edit in the main checkout, see What Armada relies on.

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

**The kept defaults.** The defaults a repo has been offered are kept in
`.armada/internal/defaults/roles/<mark>.md`, as Armada had them, for as long as
something needs them, see Clearing out below. That is what a changed file is
compared with. `armada.json` lists, per role Armada comes with, the marks of all
the defaults the repo has been offered, oldest first, also of those that are
gone: that tells an older build from a newer one.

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

**One pass.** All that a new build brings to a repo comes in one pass, the
upgrader. It moves the folder to the build's layout, see The layout below, sets
the repo up or updates its role files, and last clears out what is no longer
needed. The screen, `armada settings` and `armada init` run it, and there is no
other way in.

**When.** The screen updates when it starts, before it draws. A session on the
settings updates before it opens and again when it ends, from the screen and
from `armada settings` alike, see Settings under Roles. `armada init` updates
when it is run. No other command does, so no agent changes a role file by
calling Armada. For the agents that run, an update is as any change to a role's
file, see Roles. The two differ in what the user has asked for. `armada init`,
and Enter on the screen's welcome, make the folder in a repo without one, and
write a default role again that the user deleted. The screen by itself and
`armada settings` do neither: in a repo without a fleet they write nothing.

One at a time runs the pass or notes that the news is read: when the screen and
`armada init` start at the same moment, one waits for the other and goes on from
what that one wrote. When the pass fails in a folder that has the build's
layout, as in one that cannot be written, the screen shows the tree all the
same, with the error under it and with the news. That is what `armada.json`
holds, and the files that wait as far as the pass got: it takes the roles by
name, so one that it cannot read hides those after it that wait, and when it
fails before the role files none is named. When a move to a new layout fails,
the folder cannot be read, and the screen stops with the error.

**What is kept.** An update keeps the files it changes, as they were, in
`.armada/internal/updates/<id>/before/`. `<id>` is the time, as a voyage's. What
it did to each file, with the marks of the defaults, is in `armada.json` until
the user has read the news, or a later update has changed files. The newest ten
updates have their files kept. An update that fails at one role stops there, and
notes and keeps what it did before that in the same way: the next one finds those
files up to date, and does the rest.

A role file is replaced in one step, so it is whole whatever happens, with the
old text or the new, and keeps the mode it had. One that is read-only is updated
like any other: it is a file without a mark that updates leave alone. One that is
a link stays a link, and the file behind it is replaced. When a file cannot be
replaced, the copy just made of it is removed again, so an update that keeps
failing does not push the real ones out of the ten.

**Clearing out.** Every pass ends by removing what earlier builds left and
nothing needs any more. It says nothing of it, as there is nothing for the user
to do. Git ignores the folder, so what is removed is gone for good.

- Of `updates/`, the newest ten stay, whatever their age. The one that the
  unread news names stays too, also as an eleventh.
- A kept default stays when it is the build's own for a role, when a file in
  `roles/` is marked with it, also one that waits for the user, when the unread
  news names it, or when a file in the `before/` of an update that stays is
  marked with it.

It takes only what Armada made, by name: in `updates/` the folders named as an
update's id, and in `defaults/roles/` the files named as a mark. Anything else
stays, and does not count towards the ten. It finds all that is needed before it
removes anything, and when it cannot read a role file, a file in a `before/` or
the record, it removes nothing. Nor does it run when a move or the update of the
role files has failed. When it fails itself, that is an error of the pass, and
the next one tries again.

One loss comes with it. A changed role file that comes back from outside
`roles/`, such as from another branch, a clone or a backup, may find that its
default is gone. It is then left as it is and waits for the user, as a file from
another repo does.

**The news.** `armada.json` holds one report of what the user has not read: every
move to a new layout, and the last update that changed role files. While it
does, and while a file waits, the screen says in a line over its keys what the
build did, such as "This build of Armada replaced admiral.md with its new
default and merged a new default into surveyor.md." Of a role new to the repo it
says that it wrote the file: "This build of Armada wrote lookout.md, scribe.md,
swabbie.md and watch.md." A move opens the line: "This build of Armada moved its
own files into .armada/internal/." A later update that changes role files takes
the place of the one before it in the report, and the moves stay.

The session on the settings, which `s` opens, begins with the news: what is new
in each default, whether a merged file still reads well, the files that wait,
which it merges with the user, and whether the governor follows an old guide. A
file waits also when the two clash over a setting, such as `enabled`, `model` or
`tools`, as the settings are part of a default like the rest of it. When the
session ends without an error the news is read, and the screen says only what
still waits. When it ends with one, or the news cannot be noted as read, the news
stays. Esc puts the news away without the session, and reads it too. The line
under the news names both keys, for every kind of news, also a move alone and
after a pass that failed. The session is on offer after every update that changed
a guide, also one that went without a hitch: it is how the user learns what
changed. From a shell, `armada init` says in the same line what it did, where the
old files are, and that `armada settings` goes through it. When the pass fails it
says what was done before that, and then the error.

**A first set-up is no update.** A repo that gets its role files for the first
time has no news of them, see A first run.

**The layout.** `armada.json` also holds the layout of `.armada/`, a
number that goes up when a build must change what is there. It is 2 now, as
under State. Every command checks it, and stops in a folder with a higher
number than it knows, naming the build that wrote it, and writes nothing there.
In a folder with a lower number the screen, `armada settings` and `armada init`
move it to the new layout before anything else they do, and it is in the news.
Every other command stops, and says that the user must start the screen or run
`armada init`: an agent has no part in it.

The move goes in steps, one from each layout to the next, in a table in
`internal/update/steps.go`. The build's layout is the one that the last step
ends on, so the number cannot go up without a step. The pass runs the step for
the folder's number, reads the number again, and goes on until it is the
build's. A step that does not raise it by one is an error. The rules for a step:

- It can be done twice, and writes its own next number last. So a move that was
  cut short is finished by the next pass, from the last step that ended.
- It has a sentence for the news, which it puts in the report in the same write
  as its number.
- It takes what Armada made, by name, and leaves anything else where it is. A
  file of the user's that it overwrites or removes it keeps first, as an update
  keeps a role file. No step has needed that yet.
- It leaves `voyages/` and `roles/` alone, and the lock for updates where it is.
  Agents run in the worktrees and read their letters while it is done.
- It names the paths and the number of its own two layouts itself, and asks
  nothing of the code for the newest one. It changes `armada.json` without
  reading it as that code does, and what it does not know there stays.

For the same reason a build reads only the number, and the name of the build
that wrote it, until the folder has the build's own layout. Those two are in
`armada.json` in every layout.

**From layout 1 to 2.** The first layout had no `internal/`: `armada.json`,
`governor.json`, `locks/`, `defaults/` and `updates/` stood at the top. A folder
is of that layout when its record stands there and `internal/` has none,
whatever number it holds. The step moves those into `internal/`, the record
last, but for two: what `defaults/` held goes to `internal/defaults/roles/`, and
`locks/` is removed, as locks are made anew. It writes `.armada/.gitignore` when
there is none.

## Commands

For the user:

| Command | Does |
| --- | --- |
| `armada` | Opens the screen. In a repo without `.armada/` the screen first offers to set it up, see The screen. |
| `armada web` | Serves the tree as a web page on this machine, see The web page, and prints its address. It runs until Ctrl-C. |
| `armada version` | Prints which build this is, as Go stamped it: the tag, for a build from a tagged commit, and otherwise the commit's time and hash, with `+dirty` when the checkout had changes that were not committed. `armada --version` says the same. |
| `armada init` | Creates `.armada/` with the roles Armada comes with, and a `.gitignore` in it that has git ignore the folder. The repo's own `.gitignore` is left as it is. Run again it updates the role files, and moves a folder with an older layout to the new one, see Updates. It says what it did. |
| `armada role ls` | Lists the roles with their model, tools and description, a role that is turned off as such, and for a file that follows a default whether it is unchanged or changed. |
| `armada settings` | Opens Claude Code in the terminal, in the main checkout, to change the roles and settings with the user, and to go through the news, as `s` does in the screen, see Settings under Roles. When the session ends it lists the roles, says what is wrong with a role file and what still waits, and when the governor follows an old guide how it gets the new one. In a repo without `.armada/` it fails, and says to run `armada init`. |
| `armada new [name]` | Creates the voyage: worktree, folder, and the admiral. `--base` and `--branch` name another base and branch than those under State. Text after `--` is the voyage's first letter, to the admiral. More than one word before the `--`, and a `--` with no text after it, are refused. |
| `armada governor` | Makes sure the governor's session runs, see The governor. In Rex it then shows the governor to the right of the pane it is run in, in place of a voyage shown there, and focuses it; elsewhere, and in a Claude Code session, it only says how to attach. `--pause` pauses it, and `--end` ends a paused one's session. |
| `armada open <name>` | Shows the voyage in panes to the right of the pane it is run in, as Enter on its line does in the screen, see there: it too resumes first a voyage that needs it. It says what the resume did, and fails after showing the voyage when an agent could not be brought back. Outside Rex, and in a Claude Code session, it fails, and says that panes need Rex. |
| `armada pause <name>` | Pauses the voyage, see A voyage's life. With `--idle` it refuses, changes nothing and names the agents when one has a turn under way or about to start: one that works, one on a permission prompt or another question in the middle of a turn, and one that is about to start, see Letters. |
| `armada resume <name>` | Brings a voyage back after a restart, or opens a paused or archived one again, see A voyage's life, and says which agents it restarted. In Rex it then shows the voyage, as `armada open` does, unless it is run in a Claude Code session, as the governor's: then it shows nothing. |
| `armada archive <name>` | Archives a paused voyage, after a question that `--yes`, or `-y`, skips, see A voyage's life. |
| `armada delete <name>` | Deletes an archived voyage for good, after a question that `--yes`, or `-y`, skips, see A voyage's life. |
| `armada forget [name]` | Takes a paused or archived voyage off the tree, without a name lists the forgotten ones, and with `--undo <name>` brings one back, see A voyage's life. |
| `armada log [voyage]` | Prints a voyage's letters in the order they were written, and a tally of who wrote to whom, see Letters. Without a name it is the voyage whose worktree it is run in. `--brief` prints one line per letter, and `--follow` goes on and prints new ones as they come. |
| `armada status` | Prints the tree, with the governor's line first once the governor has a session or an unread letter, then each worktree of Armada's that no voyage has, in a voyage's folder. `--json` for scripts: the voyages but the forgotten ones, each with its `state`, without the governor and those worktrees. There an agent on a permission prompt, or on another question in the middle of a turn, has `"onPrompt": true`. |

For the agents. Inside a voyage's worktree the worktree names the voyage:

| Command | Does |
| --- | --- |
| `armada guide [role]` | Prints a role's guide from its file, and without a role the admiral's, each with what Armada adds, see The guide under Roles. When the governor's own session asks for its guide, Armada notes that it read it, see The governor. |
| `armada send <to> <file>` | Files a letter to a role, the admiral or the governor, and tells it so, see Letters. `-` reads the letter from stdin. `--voyage <name>` names the voyage from outside its worktree. It prints the letter's number, where it is and what was done with its reader. |
| `armada inbox` | Prints the caller's unread letters and marks them read, see Letters. With none it says so. |
| `armada log` | Prints the voyage's letters and marks none read, see Letters and the commands for the user. `--brief` prints one line per letter. |
| `armada rename <name>` | Gives the voyage a name. The branch follows, unless the user chose it with `--branch`: then only the name changes. When the branch would follow and is pushed already, or has a PR, the rename is refused. The voyage's panes get their new labels; when one does not, the others still do, the voyage is renamed all the same, and the command says what went wrong. The folder and the worktree stay where they are. Armada reads the branch from `voyage.json`, not from git, so the admiral's guide says to change the name and the branch with this command only, and the guides of the roles it directs leave the branch alone. |
| `armada pr [number]` | Records the voyage's pull request, so the tree shows it. Without a number it looks up the branch's PR with `gh`. |
| `armada stop <role>...` | Stops the named agents in the middle of their work, for when the user calls something off. The next letter to one continues the same conversation. A name that is no agent of the voyage is refused, and so are the admiral and the governor: none of those named is stopped then. |
| `armada wait` | Returns when the caller has unread letters, when an agent waits on a permission prompt or another question in the middle of a turn, or when nobody else is at work, see Letters. `--past <role>...` leaves out the prompt that each named role is on when it starts. |

The governor, in the main checkout, runs `armada guide governor`, `armada
inbox`, `armada send --voyage <name> admiral -`, and for the user `armada
status`, `new`, `pause`, `archive`, `resume` and `forget`.

## State

`.armada/` in the repo's main checkout, ignored by git:

```text
.armada/
  .gitignore          # "*": git ignores the folder, this file included
  roles/
    <role>.md         # a role: settings on top, its guide below
  internal/           # Armada's own: nothing in it is for the user to edit
    armada.json       # the layout, the defaults offered, the news not read
    governor.json     # the governor's session id and the guide it has read
    screen.json       # whether the screen lists the keys and shows the details
    locks/            # the governor's lock, and the one for updates
    defaults/
      roles/
        <mark>.md     # a default that something here follows, as Armada had it
    updates/
      <id>/
        before/       # the role files it changed, as they were
  voyages/
    <id>/
      voyage.json     # the voyage: name, branch, base, worktree, agents
      plan.md         # the admiral's own: the plan,
      notes.md        # what it writes down along the way,
      summary.md      # and what came of it all, when the voyage is done
      letters/
        <to>/         # an agent's inbox, the governor's among them
          <number>-<from>.md   # a letter, put here by "armada send"
      locks/          # Armada's own: the locks of the voyage and its agents
      worktree/       # the voyage's git worktree, where its agents work
```

Armada writes `.armada/.gitignore` when there is none, and never changes one
that is there. So a user can share the roles: they have the file hold
`/voyages/` and `/internal/` in place of `*`, and check in `roles/` and the
file. A line for `.armada/` in the repo's own `.gitignore` has to go, as git
does not look inside a folder ignored there. To stop, the `*` comes back and
`git rm -r --cached .armada` takes the files out of git. The commit names no
path, as git would take the files from the folder and add them back. The files
stay in the checkout where that is done, until it goes to a commit that has them
and from there to one that does not: that deletes them, as it does for whoever
pulls the commit. So a user who stops on a branch, switches back to `main` and
merges loses `roles/` and `.armada/.gitignore`, and what they had edited
already at the switch, unless they copied both aside first. The session on the
settings does either with the user and warns of this, see Settings under Roles.
That goes as far as git does, and what Armada itself still needs for it is under
Known issues and follow-ups.

Armada belongs to one repo and always behaves as if started in its root,
whatever folder or worktree of the repo it is started in: it finds the main
checkout through git (`git rev-parse --git-common-dir`) and uses the
`.armada/` there. Outside a git repository every command but `version`
stops and says so. In a repo without `.armada/` the screen offers to set it
up, `init` does, and the other commands say to run `armada init`.

When `voyage.json` was last written is when the voyage last changed. Commands
write it at the same time, as two agents that send a letter do. So a command
that changes it locks the voyage for a moment, with the file `locks/voyage` in
its folder, reads the record again, and writes only its own change. A command
that starts or continues an agent, or knocks on it, holds a lock of that
agent's for as long as it takes, the file `locks/agent-<role>`, and the voyage
is free meanwhile. A step of the voyage's life, which is its start, a pause, a
resume, an archive, a forgetting or a delete, holds the file `locks/step` for
as long as it takes. The governor's session has such a lock too,
`.armada/internal/locks/governor`, one for all voyages, as their letters go to
the same governor. So have `armada.json`, the layout and the updates of role
files, `.armada/internal/locks/update`: whoever takes that one reads
`armada.json` after it has it. A lock goes with the process, so nothing is left
locked.

`voyage.json` holds the voyage's name, branch, base, worktree, PR number, its
`state`, which is `open`, `paused` or `archived`, and whether it is forgotten;
the number of its newest letter; and per agent the session id, the newest
letter it has read, the voyage's newest letter when it last read one that asks
for a letter back, the newest letter it was told of, and when it was told. The
governor has such an entry too once it gets a letter, without a session id. What
a letter says, who it is from and who it is to is in its file alone.

The worktree is `.armada/voyages/<id>/worktree/`, on the voyage's branch, and
`voyage.json` records the path. That is where Armada looks for it, wherever it
points, and nothing moves it. So a voyage is one folder and a branch. Neither
the worktree nor the folder carries the name, so a rename moves nothing an
agent was told about: Claude Code ties a session to the folder it runs in, and
a moved worktree could not be resumed.

The base, what the branch starts from, is the default branch of the remote
`origin` as git knows it (`origin/HEAD`). Where git does not know it, the base
is the remote's copy of the branch the main checkout is on, and in a repo
without a remote that branch itself. `--base` names another.

The branch is the voyage's name, or what `--branch` says. A voyage without
a name starts on `armada/<id>`.

Agents are tracked by session id. A session is started with a name, the
voyage's for the admiral, `<voyage> <role>` for the others and
`<repo> governor` for the governor, but Claude Code retitles it from its
conversation, so names are labels only.

## What Armada relies on

Last seen is the day, and the version of Claude Code where it was noted. A row
without a day was tried with Claude Code 2.1.347 and Rex on 2026-12-14.

| Need | Command | Fact | Last seen |
| --- | --- | --- | --- |
| Start a session | `claude --bg -n <name> --model <model> --tools <a,b> -- <prompt>` | Returns an id at once. The session runs on that model and lists only those tools. | 2026-12-15 |
| Keep the settings on resume | `claude --bg --resume <session id> --model <model> --tools <a,b>` | Without the flags the resumed session keeps its model and has every tool again; with them it has only those tools. | |
| Edit in the main checkout | `--settings '{"worktree":{"bgIsolation":"none"}}'` with `claude --bg`, on start and on resume | Without it a session there is refused edits, also of a file git ignores; with it the session edits in place. It does not survive `claude rm` and a resume. A session started without it and resumed with it edits in place. | 2026-12-16, 2.1.348 |
| List and state | `claude agents --json --all` | `working`, `done`, `waiting` with `waitingFor` on a permission prompt. A session between turns is `idle`, and its state is Claude Code's summary of the last turn: one that ended on a question has been summed up as `blocked`, `working` and `done`. So the state decides nothing for an admiral, which works only by its status and its tempo, the next row, see When the admiral waits. | 2026-12-17, 2.1.351 |
| A turn, or between turns | `tempo` in `~/.claude/jobs/<id>/state.json`, or in `jobs/` under `CLAUDE_CONFIG_DIR` when that is set | The list says `busy` in a turn, and also between turns while a background command of the session runs, as `armada wait` does for the admiral. The tempo is `active` in a turn, and between turns `idle`, or `blocked` after a question. So a busy admiral or governor is in a turn only when its tempo is `active`. The record is Claude Code's own and not made for others to read: when it is missing or says no tempo, a busy admiral is shown as working. | 2026-12-17, 2.1.351 |
| The user's connectors | `claude --bg`, with and without `--tools` | Both sessions list the tools of the user's connectors a few seconds after they start. Not tried: calling one from a session with a `--tools` list, which lacks the built-in tool that loads them. | 2026-12-16 |
| The starter's `PATH` | `PATH=<folder>:$PATH claude --bg ...` | The session's shell has the folder on its `PATH`, so an agent runs the `armada` its starter found. | 2026-12-16 |
| Continue a session | `claude rm <id>`, then `claude --bg --resume <session id> -- <prompt>` | Same id, same conversation. Without `rm` it starts a copy. | |
| Continue with a pane attached | The same, then `claude attach <id>` in a new pane | `claude rm` closes the pane, and the tab when it was the only pane. The new pane shows the whole conversation. | |
| Merge a new default into a changed role file | `git merge-file -p <ours> <original> <theirs>` | Exits with the number of conflicts, and prints the merged text. Changes on lines next to each other count as a conflict. | |
| Hand a running session a prompt | `claude --resume <session id> <prompt>` in a pseudo-terminal, in the session's folder | Prints "Sent your prompt" after about 3 seconds. One that works reads it and goes on, an idle one takes a turn, see A prompt handed over below. | 2026-12-17, 2.1.351 |
| Stop a session | `claude stop <id>` | Listed only with `--all`, with state `stopped`. A new prompt after `claude rm` continues the conversation. | |
| Restart a session | `claude rm <id>`, then `claude --bg --resume <session id>`, with no prompt | Listed again as idle, with its conversation and no new turn. | |
| Move a running session to the installed build | `claude respawn <id>` | Took 1.3 s. Same id, conversation, model and tools, and a terminal attached to it stays open. Text typed there and not sent is lost. A prompt handed over right after it is taken. A session at work is restarted too, and its turn cut off: only Armada's own rule spares it. The flags it was started with are kept, the governor's setting to edit in place among them, by its record in `state.json`: an edit after it was not tried. Tried from a build to the same one, from a bare terminal and from inside a session: not across two builds, and not in a Rex pane. | 2026-12-24, 2.1.358 |
| A session on another build | `claude --resume <session id> <prompt>`, as above | Refuses, with "Your prompt was not sent to it: it runs a different Claude Code build." Armada goes by the words after the colon. Should they change, the knock is one that failed as any other. So is one refused with "its background service runs a different Claude Code version", which a client older than the service gets. A new session gets the service's build, whichever `claude` starts it, so one is on another build only when it was left up over an update. | 2026-12-24, 2.1.358 to a session on 2.1.357 |
| A branch's PR | `gh pr list --head <branch> --state all --json number,state` | An empty list for a branch without one. | |
| A PR's state and checks | `gh pr view <number> --json state,isDraft,statusCheckRollup` | `state` is `OPEN`, `MERGED` or `CLOSED`, and `isDraft` tells a draft. Each check run has a `status`, `COMPLETED` when done, and then a `conclusion`; a status context has a `state` instead. gh writes hints to standard error, which is no part of the answer. | 2026-12-19, gh 2.107.0 |
| Edit in a voyage's worktree | The same setting, with `claude --bg` started in the main checkout | The session writes and edits files in a voyage's worktree. | 2026-12-20, 2.1.353 |
| A worktree's work | `git --no-optional-locks status --porcelain=v2 --branch` | One command: a line for each changed or new file, and `# branch.ab +<ahead> -<behind>` when the branch has an upstream. Without one, `git --no-optional-locks rev-list --count <branch> --not --remotes` counts what no remote has. A plain `git status` refreshes the index and takes `.git/index.lock` to do it: every 3 seconds that made one in six of an agent's `git add` fail. | 2026-12-19 |
| When a session's turn started, or its last turn ended | The last line of `projects/<folder>/<session id>.jsonl` under Claude Code's folder that is a prompt, or a turn's end | A prompt has `"type":"user"`, no `isMeta`, and text for its `message.content`. A turn's end has `"type":"system"` and `"subtype":"turn_duration"`. See The transcript below. | 2026-12-19, 2.1.353 |
| Whether a session has a process | `claude agents --json --all` | One with a process has a `pid` and a `status`; one that is `done` and has none has neither. So a session runs when it has a status. | 2026-12-17, 2.1.351 |
| After a reboot | `claude agents --json --all`, `claude attach <id>` | Sessions that had ended their turn are still listed as `done`, with no status and no process, and attaching shows the whole conversation. One that had been removed comes back from its transcript with the restart above. | 2026-12-16 |
| Shared worktree | Sessions started inside one worktree | Both write there; `claude rm` leaves the worktree. | |
| Who runs a command | `CLAUDE_CODE_SESSION_ID` in the environment | Claude Code sets it to the session's id for the commands a session runs, and its changelog says so. Who writes a letter, whose inbox is read and which guide the governor has read rest on it. | 2026-12-17, 2.1.352 |
| Whether Armada is in Rex, and in which pane | `REX_BLOCK` in the environment | Rex sets it to the pane's id in a terminal it opens, and `rex skill show` says so. In a Claude Code session it may be another pane's, see below, and Armada goes by it only to tell that Rex is around. | 2026-12-27, Rex 1.0.1 |
| Open an agent's pane | `rex split -s <block> -b <block> --split=right --ratio <n> --label <label> ... -- claude attach <id>` | Claude Code's own interface in each pane. | 2026-12-27, Rex 1.0.1 |
| Find panes by label | `rex window ls -s <session> --json` for each session of `rex ls --json` | Tabs and panes with their labels. | 2026-12-27, Rex 1.0.1 |
| Find the tab of a pane | `rex window ls -s <block> --json` | The tabs of the session the pane is in: `-s` takes a pane's full id. One call takes 0.02 s, so the screen makes one at each refresh. For a pane that is gone it fails with `session target "<block>" not found`, and Armada goes by those words. | 2026-12-27, Rex 1.0.1 |
| The share a pane gets | `ratio` and `--ratio` | A first guess. The user drags borders, and Rex's app can balance the splits of a tab (`pane.balance`), which the server never does by itself: a tab of the user's stood at half and half between the tree and the admiral, with no border dragged. | 2026-12-23, Rex 1.0.1 |
| Close panes | `rex block close -s <block> <block>`, once for each pane | The sessions keep running. What else runs in the pane ends, also the command itself when it is run there. For a pane that is gone it fails with `block target "<block>" not found`, and Armada goes by those words. | 2026-12-27, Rex 1.0.1 |
| Copy a text | OSC 52: `ESC ] 52 ; c ; <base64> BEL`, written by the screen | In a Rex pane the text is on the Mac's clipboard: `pbpaste` printed it. | 2026-12-22, Rex 1.0.1 |
| Relabel a pane | `rex block rename -s <block> <block> <label>` | The pane is listed under its new label. | 2026-12-27, Rex 1.0.1 |
| Show a pane | `rex focus -s <block> <block>` | Switches to the pane's tab and focuses it. | 2026-12-27, Rex 1.0.1 |

A background session started outside a worktree refuses file edits until it has
made a worktree of its own. Starting it inside the voyage's worktree avoids
that. The governor is started outside one, in the main checkout, and makes the
changes the user asks it for there, so it gets the setting that lifts this, on
every start and every resume. No voyage's agent gets it.

**A prompt handed over.** Armada takes the words "Sent your prompt" as the
sign that it worked, and anything else within 20 seconds as a failure, with
the refusal for another build told apart. A session in the middle of a command
reads the prompt when the command is done and goes on with its work, or, by one
agent's account, has the command moved to the background and reads the prompt
during it. Hanging up then ends the command and leaves the session as it was.
Not tried: a session attached in a Rex pane, one on a permission prompt, and one
whose process Claude Code ended by itself.

**The transcript.** The text of a prompt is a string or stands in blocks of
type `text`; a tool's result is a user's line too, with blocks of type
`tool_result`. A letter handed to a session is a prompt like any other. Claude
Code goes on writing the file between turns, such as a `pr-link` line, and one
governor's file was changed an hour after its last line: so the file's time of
change says nothing. Armada reads the last 8 MB: a turn that started or ended
before them has no time. The file is not made for others to read: what is not
as expected is left out.

**Trust.** `claude --bg` refuses to start in a folder Claude Code does not
trust yet, and says to run `claude` there once. Armada passes that message on.
Trust follows the repo, not the path: a session starts without a question in a
worktree of a trusted repo, in the voyage's folder at
`.armada/voyages/<id>/worktree/`, under `.armada/worktrees/` or outside the
repo. A new repo below trusted folders is refused, in its `.claude/worktrees/`
too. Last seen on 2026-12-18 in the voyage's folder, and on 2026-12-15 for the
rest.

Armada never starts a Rex server: it calls `rex` with `--autostart=false`.
`armada send` asks Rex about panes whenever there is a `rex` to ask.

**Which Rex session.** Without `-s`, `rex` answers for the session that the pane
in `REX_BLOCK` is in. In a Claude Code background session that pane is no sign
of anything: Claude Code's service hands every session, in any repo, the
`REX_BLOCK` of the pane it was itself started from. When that pane is alive,
`rex window ls` lists its session and not the voyage's, and a pane of another
session is "not found". When it is gone, and there are two sessions, `rex
window ls` fails with "requires one session". Both were seen on 2026-12-27 with
Rex 1.0.1. So Armada never leaves the session to Rex: it looks for labels in
every session, and names the session with `-s` when it acts on a pane, by the
pane's own id. In a Claude Code session, one with `CLAUDE_CODE_SESSION_ID`, it
takes itself to be in no pane. The cost is that a `claude` the user runs in a
pane of their own cannot open a voyage beside itself: the tree or a shell does.
What goes wrong in Rex is told to an agent all the same, for as long as
`REX_BLOCK` is set. A session that closes while Armada looks through them is
passed over; any other failure ends the search. A pane that is gone when Armada
comes to close it, as `claude rm` closes the pane of the session it removes,
counts as closed; any other failure to close is an error, after the other panes
are closed. Armada tells what is gone by Rex's words, read from the real Rex
1.0.1 on 2026-12-27: `session target "<id>" not found` from `rex window ls`, and
`block target "<id>" not found` from a command that acts on a pane, also when it
is the id for `-s` that Rex does not find.

`rex split`, `rex focus`, `rex block close` and `rex block rename` take a pane's
id for `-s`, as `rex window ls` does. That was tried on 2026-12-27 with Rex
1.0.1 and two sessions, from a Claude Code session whose `REX_BLOCK` named a
pane of the other one: a role that was started got its pane in the voyage's
tab, a rename relabelled all panes, a pause closed a pane with the admiral's
label, and `armada resume` resumed, showed nothing and ended without an error.
`rex focus` was run by hand. What was not tried is under Open questions.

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
- `internal/gh`: the GitHub CLI commands Armada calls.
- `internal/fleet`: what a front end shows and can do, without how it is drawn:
  the tree's sections and their order, the filter, the questions before a step
  and the words for states, ages and pull requests.
- `internal/ui`: the screen (Bubble Tea, Lip Gloss).
- `internal/web`: the web page: its server, templates, style and script,
  embedded, and the letters' Markdown as HTML (goldmark).
- `internal/role`: role files, and the ones Armada comes with, embedded.
- `internal/version`: the build's version, from Go's build info.
- `internal/update`: the upgrader, which brings a repo's folder up to a build:
  the steps from an older layout, the role files and the clearing out. The
  folder's record, `armada.json`.
- `internal/folder`: the name of the folder a repo keeps its fleet in and of
  Armada's own folder there, the ids of what is in it, and paths as they are
  from the main checkout.
- `internal/atomicfile`: replacing a file in one step, with its mode kept.
- `internal/lock`: the locks that have commands take turns.
- `internal/proc`: how the programs that Armada calls are started.
- `internal/jsonfmt`: the format of the JSON that Armada writes, and the
  lenient reading of what other tools write.
- `internal/fakeclaude`, `internal/fakerex`, `internal/fakegh`: stand-ins
  for tests, and `internal/fake`, which keeps every test from the real
  tools.
- `internal/testkit`: git repos and files for the tests.

Tests exercise Armada against stand-ins for `claude`, `rex` and `gh` put on
`PATH`, and against real git in temporary repos. Each stand-in is the test
binary itself, linked under the tool's name. The Makefile has `check`, which
is `fix`, `fmt` and `vet`, `nilaway` (a search for nil dereferences), `test`,
`cover`, `build`, `clean`, `demo`, `install-user` (to `~/.local/bin`), `tidy`
for `go.mod` and `upgrade` for the dependencies and tools. `make cover` runs
the tests and fails when they cover less than 93% of the module's statements,
the stand-ins left out. The Go version is marked `UPGRADE_POINT` in `go.mod`
and is raised by hand.

What a change keeps in step with itself, and the checks it passes, is in
`CLAUDE.md`.

## Not in version one

- Agents that outlive a voyage, with a memory of their own. The governor is
  long-lived, and knows only its guide and its conversation.
- Beads, or any tracker, in place of the letters.
- Agents that are not Claude Code sessions.
- Claude Code's own messages between sessions in place of letters: they go by
  a name that Claude Code changes, are lost on a session that is gone,
  cannot be sent by a program, and leave no record.
- Voyages from before the letters: their tasks and reports are not read.
- Roles shared between repos.
- Checked-in roles that work well: a user can check them in, see State, and
  Known issues and follow-ups has what is missing.
- A role's effort level, MCP tools or permission mode as settings.
- A setting for where worktrees go.
- A tree pane sized to its content. It gets a fixed share.
- Other terminals than Rex, as something Armada supports.
- Rendering a conversation inside Armada.
- The web page from another machine, or with several repos on it.

## Open questions

What this spec describes is built. Not yet tried for real, and covered by
tests only:

- A governor and an admiral that write to each other. In the trial an admiral
  wrote to a governor that did not run.
- An agent that was in the middle of a turn when the machine went down.
- `armada governor` from a shell, outside Rex.
- `armada web` over a real fleet, and in more than one browser.
- Closing panes that are in two Rex sessions at once, as a pause does when the
  voyage has panes in both.
- Enter in the tree, and `armada open` from a shell, since Armada names the Rex
  session by a pane's id.
- A session on the settings in a repo with running agents, or with a governor
  that follows an old guide.
- `s` in Rex with panes beside the tree: that they close first, and that nothing
  opens there while the settings open.
- A role file from another repo.
- `c` from the tree in a tab on screen. On 2026-12-22 and 23 it was tried in a
  Rex session without a window: it said `Copied`, and nothing reached the
  clipboard. From a Rex pane on screen a copy with OSC 52 did, but that one was
  not made by `c`.
- The watch on a real event: a review, a comment, a merge or a close.
- An admiral or governor left up over a real update: refused, restarted on the
  new build and told. On 2026-12-24 the refusal and the restart were tried
  apart, the restart from a build to the same one, and not in a Rex pane.
- `armada wait --past` with real sessions.
- A melee with real agents, on the words of the guides. On 2026-12-25 the crew of
  one voyage worked this way from the admiral's letters alone, before any guide
  said it. A longer text, from which these words are cut, was tried on paper that
  day by two fresh sessions, which wrote out what they would do. Not tried: a
  melee called while a role changes the worktree and another has not started, and
  one that the user stops.
- A governor on its guide's passage on the changes it makes itself, beyond a
  trial. On 2026-12-24, with the guide of a719617, four fresh sessions, not
  governors that Armada started, each read the guide and got one request, in a
  scratch repo with no remote. None ran an `armada` command. Asked for a typo
  fix, one edited the file on main, committed nothing, and said what it changed
  and that it was not committed. Asked for two new flags with tests and the
  README, one changed nothing, said that it was more than a small change,
  offered a voyage, named the branch as the other way, and waited. After a no
  to the voyage, one changed nothing, offered a branch and waited. After its
  typo fix, with an uncommitted change of the user's in another file, on
  "commit it" one committed its own file alone, by name, on main, and said that
  the user's file was left and nothing was pushed. Not tried: a governor that
  Armada starts, on a real build; a yes to the voyage, through to `armada new`;
  a yes and a no to the branch; a change to a file that holds the user's
  uncommitted changes; and where a small change ends, as the session asked for
  the two flags said the request sat on the line.
- The admiral on the one yes, beyond a trial on paper. On 2026-12-21, on this
  change as it was before its last fixes, three fresh sessions read the guide
  and wrote out what they would do: for a small change, for a large one with
  a plan that changed twice after the yes, and for three first letters from
  the governor that set the course ("implement it, no review", "have PR 17
  reviewed, just that", "just do it yourself, don't ask"). Each worked on a
  plan, sent only the lookout and the mutineer before the yes, and asked
  once, or not at all where no yes was needed. Not tried: a real voyage on
  the new build, with real roles.

Undecided:

- **A reboot in the middle of a turn:** is the session listed afterwards,
  and as what? Resume restarts only what does not run.
- **Polling:** `armada wait` looks every 3 s, and three looks cost 0.25 s of
  CPU. Is that still fine over an hour, with the screen open as well?
  An open web page adds one load about every 3 s, however many tabs it is in.
- **A course without a remote:** the course goes on to a push and a draft PR.
  Nothing has the admiral look for a remote first, or says where the course
  ends in a repo without one. Local by default, under follow-ups, would
  settle it.
- **A guide of a role turned off:** `armada guide <role>` prints the guide of
  a role that is turned off without a word that it is off. Should it say so?

## Known issues and follow-ups

What is known to be wrong, and what is to come. A change that settles one
takes it out in the same commit.

Bugs:

None known.

Follow-ups:

- **A watch keeps its voyage at work** (see When the admiral waits): so
  `armada wait` cannot tell that another role's session died without a letter,
  and the admiral checks `armada status` itself. A way to leave a waiting
  watch out of what counts as at work would settle that, and let
  `armada pause --idle` pause the voyage.
- **Checked-in roles:** a user can check `roles/` in, see State. Open is:
  - Which copy is read, once each worktree has one: today it is the main
    checkout's, whatever the voyage's branch has.
  - How updates go across machines whose records of the defaults differ: each
    has its own `internal/`, and each merges a new default by itself.
  - What a fresh clone does: it has the roles and no record. So a default that
    the team deleted is written again, and a changed file whose default is not
    kept there waits for the user.
- **Scrolling a tall tree:** moving up keeps the selected line at the bottom
  of the pane, as nothing remembers where the view stood, and nothing marks
  the lines above or below the view.
- **Local by default:** Armada assumes no forge and no ticket system, and a
  repo opts into them. A voyage then ends on a branch that is ready, with its
  commits named, for the user to merge. Where the assumption is today:
  - In the code, little: `internal/gh` alone calls `gh`, for `armada pr` and
    for a PR's state in verbose mode, and `voyage.json` has a `pr` number that
    the tree shows. The base already falls back to the local branch in a repo
    without `origin`.
  - In the guides, most of it: the admiral's course goes on to push, a draft
    PR, CI and PR comments; the surveyor reads CI's results; the mutineer
    challenges "a plan or a PR"; a voyage's name has the ticket first.

  Undecided is where the opting in lives: Armada detects a remote and a
  working `gh`; a setting in `armada.json`; or the defaults say nothing of
  PRs and CI, and a repo says so in its own guides. With it goes whether the
  tree's PR column stays GitHub's, or becomes a label the admiral sets.
- **A stowaway:** a session in a voyage's worktree that is not one of its
  agents, which the tree hides today. Claude Code's list has each session's
  folder, so Armada could show one under its voyage. It could also be put
  aboard on purpose: a session the user starts on a voyage, that the admiral
  does not write to and that answers only to the user. Pausing and archiving
  would have to stop it or name it first.
- **More roles:** a pilot, which tries the build for real and edits nothing;
  a surgeon, which finds and proves a bug's cause and does not fix it; a
  navigator, which writes the plan so that the admiral only relays and
  decides.
- **Where the PR stands in the tree:** two columns after the longest name of
  any voyage, so a short name's PR stands far from it. It could stand in the
  states' column, with a longer name pushing only its own.
- **The web page's script is not tested:** the tests cover the server and what
  it sends, and nothing in the repo runs `page.js`. So a change to the page's
  keys, or to what it does with an answer, can break it with every check green,
  and has to be tried in a browser.
- **`armada forget` asks nothing:** the `f` key asks first, and the command
  does not.

Not tried for real since pause, archive and delete came (#9):

- Archiving a voyage whose session was left running.

# Armada spec

The source of truth for what Armada is. It states intent: what is described
here is what gets built. What is undecided is under Open questions, or, for
what is to come, under Known issues and follow-ups.

## Purpose

Armada takes a change to a repo through a few Claude Code agents: an admiral
the user talks to, and the roles the admiral directs: a lookout, a mutineer,
a shipwright, a swabbie, a scribe, a surveyor and a watch to begin with, the
watch turned off until the user turns it on. It
shows every voyage and every agent at a glance, and puts each agent in a pane
of the Rex terminal so the user can watch it work. Beside the voyages sits a
governor, an agent the user talks to about the fleet as a whole, and which
makes a small change itself, as a quick voyage.

It is one Go binary. The user runs it to see and manage voyages, and so does
the governor, on the user's word. The agents run it to write to each other and
to read their letters.

## Terms

The name is Armada in prose and `armada` as the command.

- **Voyage:** one change to the repo, of code or anything else in it, taken
  as far as the user wants: often from an idea to a merged PR. It has an
  id, a name, a branch, a folder, and but for a quick one a worktree and
  agents of its own.
- **Quick voyage:** a voyage without an admiral, agents or worktree, whose
  change the governor makes itself, on a branch in the main checkout, and
  records afterwards. See The governor.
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
  `.armada/roles/`. A repo starts with admiral, lookout, mutineer, scribe,
  shipwright, surveyor, swabbie and watch, and the user edits, adds and
  removes roles there. The admiral is the one role every voyage has, but a
  quick one.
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

## Rules

1. **The user talks to the admiral,** and to the governor about the fleet. A
   voyage's other agents get their work from the admiral, and write to it and
   to nobody else. Their panes are for watching. Nothing enforces this: a pane
   is a real session and accepts input.
2. **Claude Code runs the agents.** Armada starts, lists, resumes and removes
   Claude Code background sessions. It has no agent loop of its own, calls no
   model, and renders no conversation.
3. **The terminal draws the panes.** Armada draws the tree of voyages and
   agents. Rex opens the panes, each running `claude attach`, or the user's
   shell in the one that `s` opens, to the right of the tree in the same tab.
   Armada keeps no Rex ids: a pane is labelled `<role> · <voyage>`, the role
   first as it tells a voyage's panes apart when the label is cut short, and
   Armada finds the pane by that label: a pane is Armada's when its label names
   one of the voyages. The governor's pane is labelled `governor · <repo>`. A
   voyage's shell is labelled `shell · <voyage> · <mark>`, so no role may be
   named `shell`, and the governor's `governor · <repo> · shell · <mark>`. The
   mark is eight characters made of the main checkout's path. Two repos may
   each have a voyage of one name, in one Rex session, or be in folders of one
   name: their agents' panes are then taken for each other's, which loses
   nothing, but what runs in a shell ends with it, so a shell is only touched
   by its own repo.
4. **Letters between agents.** Agents write to each other in plain files in
   the voyage's folder. The chain is governor, admiral, roles, both ways.
   The guides keep it: Armada checks nothing about who writes to whom. An
   agent needs to know nothing about another agent's session, and letters,
   inboxes and numbers know nothing of Claude Code.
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
   the files and folders of its own in `.armada/` (see State), the word
   `shell` (rule 3), and three roles that were renamed, by their old and new
   names (see Updates). It gives no role but the first two a part to play: the
   other roles and the files an admiral writes are what the role files say.
   Armada comes with the admiral, seven roles for it to hand work to, the
   governor and a course it suggests, and all of them are files the user
   edits.
9. **The governor acts on voyages as wholes, and commands none.** On the user's
   word it starts, pauses, archives, resumes and forgets voyages, and it
   answers questions about them. It may write to a voyage's admiral, and the
   admiral to it. It writes to no role, stops and renames nothing, and
   changes nothing in a voyage's worktree but by archiving it. In a voyage's
   folder it writes only the `summary.md` of its own quick voyages, whose
   changes it makes on branches in the main checkout. It gives no go: the
   user's go on a plan goes to the admiral, in the admiral's pane. It deletes
   no voyage: what `armada delete` takes may exist nowhere else, so that is the
   user's, with `d`. Its guide says so, and nothing enforces it.
10. **A new build changes only what Armada wrote.** A role file is the user's
    to change in any way, and an update loses nothing of theirs. It says what
    it did, and offers to go through it. See Updates.

## A voyage's life

**New.** Armada fetches the base, creates the branch and worktree, writes
`voyage.json`, and starts the admiral in the worktree. A quick voyage is
not made so: `armada record` records it after its change, see The governor.
The admiral's first message names
the voyage, or says that it has no name yet, names its folder and says to run
`armada guide` and follow it. A text the voyage is started with is its first
letter: from the governor when the governor's session started it, and otherwise
from `user`, also when another Claude session started it. The first message
then names the admiral's inbox too. Without text, the admiral asks the user
what the change is. When the admiral does not start, for one because Claude
Code does not trust the folder, the voyage stays: Armada says that `armada
resume <name>` starts it once the cause is gone.

**From the governor.** A voyage the governor starts is an `armada new` with a
name and a text: the user's words in quotes, as they said them, and what they
pointed at, such as a ticket's id. The letter names the governor as its
writer. The admiral takes the quoted words as the user's own, and the rest as
something to read: never a go and never a decision. When the user's words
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

**The name.** A voyage without a name gets one from the admiral as soon as
it knows what the voyage is for, with `armada rename`, and before anything
is pushed. The admiral tells the user the name.

**Work.** The admiral writes to a role with `armada send`, and goes on or ends
its turn. Armada tells it when a letter comes for it. It reads the letter,
judges it, and hands out what follows in new letters. A letter that asks for
work points to `plan.md` when there is one, and otherwise holds what it
would. One that asks for a review names the PR or the commits, and the base. A
role that judges a change gets what was asked for and what was decided, and
not the admiral's case for the change or its author's.
The shipwright commits on the voyage's branch, also where the repo's
instructions say not to, as the worktree is the voyage's own: one commit for
each part that stands by itself and passes the checks, so that a reader can
review them one at a time. A role ends on a letter with its result. It writes
along the way when something changes what the admiral would do: a blocker, a
question, a finding that cannot wait, or a plan that turns out wrong. The
shipwright then goes on with what does not depend on the answer. Several
letters may be written before any is answered.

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
shipwright, the swabbie, the scribe, the surveyor and, once the user has
turned it on, the watch. A role that changes the worktree says so in its
section, in the same words in each, and the admiral has one such role at work
at a time. The try for real is for what tests cannot show, such as a text an
agent follows. Merging, marking a PR ready, deploying and releasing happen on
the user's word.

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

**The PR.** The admiral pushes, opens the draft PR, records it with `armada pr`
and sends the watch, which stays with the PR until it is merged or closed. It
writes when CI fails, when a review or a comment comes in, when CI passes after
a failure or a push, and when the PR ends, and changes nothing. A CI failure
goes to the shipwright and the admiral pushes the fix. Review comments go to
the user first. Without a watch, as when it is turned off, which is how it
comes, the admiral sees that CI passes itself. The
surveyor reads CI's results when there is a PR.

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
and closes the voyage's panes, but for its shell, which is hidden: what runs in
it goes on. The admiral's session goes last, after everything else is done and
recorded: when the admiral runs the command, removing its session ends the
command too. The voyage is marked paused before the first agent is stopped, so
that no letter starts one again, and it is open again when an agent cannot be
stopped, but for the admiral: by then the rest is done, so the voyage stays
paused, and the command says what went wrong. When Claude Code cannot list its
sessions, the pause does nothing. Nothing is lost: the worktree, the branch and
the voyage's folder stay as they are. Pausing a paused voyage runs again, and
takes whatever sessions and panes it has left. An archived voyage has nothing to
pause, and is refused.

**Archive.** `armada archive`, and `a` in the tree, take a paused voyage's
worktree, with whatever is in it, and keep its branch and its folder. An open
voyage is refused: pause it first. Before archiving it names what the branch
does not bring back: changes that are not committed, and the files that git
ignores, how many and a few by name, as removing the worktree takes them too.
It names what runs in the voyage's shell too, when the voyage has one, hidden
or not: the shell closes, and that ends. With none of these it says in one line
that nothing is lost:

```text
Archive <name>? This goes:
  - changes that are not committed
  - 3 ignored files, such as .env, bin/, node_modules/
Stays: the branch, and the voyage's folder with its letters. Resuming makes
the worktree again from the branch, with what is committed.
```

`--yes`, or `-y`, skips the question. Archiving first takes whatever sessions
and panes the voyage still has, as one whose admiral could not be stopped at
pause has, so that no session runs in a worktree that is gone. When a session
cannot be removed, or in Rex the panes cannot be closed, it stops, removes
nothing and says so. Typed in the voyage's own shell it closes that pane last,
when all else is done, as the command ends with it; so does
`armada governor --end` in the governor's. When Claude Code cannot list its
sessions, it does nothing. On a paused voyage whose worktree is gone already, or
that has none, as a quick one, archiving only marks it archived. No step happens
by itself: pausing never removes a worktree, and nothing archives a voyage that
is done unasked.

**Delete.** `armada delete`, and `d` in the tree, take an archived voyage away
for good: its local branch and its folder, with the plan, the notes, the
summary and the letters. The remote branch and the PR are left alone. A paused
voyage is refused, archive it first, and an open one too, pause it and archive
it first. No step runs the ones before it, and no flag skips one. A voyage
whose branch a checkout is on is refused, with a line that says to switch
first: git deletes no such branch. Before deleting, it names what goes, a line each, and what stays:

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
loses no commits, with a remote or without.
A voyage whose worktree is in its folder, and still there, is refused, as
deleting the folder would take the worktree along. Archiving removes it, so it
is there only when it was made again by hand.
The `Stays` line names only what there is: without a remote branch and a PR it
is left out. With nothing to lose the question is one line, such as `Delete
<name> for good? Nothing is lost. Stays: the remote branch.` `--yes`, or `-y`,
skips the question.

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
longer forgotten. The shell of a paused voyage goes on when the voyage is
forgotten, and stays hidden if it was: no key reaches it until `--undo` or a
resume brings the voyage back, and it ends with an archive or with its tab.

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
admiral shows as awaiting you, as any admiral between turns with no agent
at work, also when it has letters that it has not read. The other agents show
as idle. An agent that owes nothing comes back with its next letter. An
admiral that never started is started, with the first message that `armada
new` would have given it. Resuming a paused or archived voyage opens it again.
A quick voyage has no agents to restart and no worktree to make, so it is not
resumed: `armada resume` refuses it, whatever its state, and Enter on its line
shows the governor without opening the voyage again. Once paused or archived
it stays so.

Whenever a voyage's worktree is missing, as an archived one's is, resume makes
it again from the branch, at the path `voyage.json` records, so that Claude
Code finds the sessions' transcripts, which it keeps by the folder a session
ran in. It holds what is committed on the branch. When the branch is gone, or
is checked out elsewhere, such as in the main checkout, resume refuses and
names the cause, and the voyage stays as it was.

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
is turned off, when the voyage is not open, or when it is to anyone but the
governor in a quick voyage, which has no agents of its own.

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
background command, so Claude Code wakes the admiral when it returns. For a
letter that the admiral is not told of, as above, nothing else does.

## The governor

The governor is the one agent outside the voyages: a Claude Code
background session in the main checkout, which the user talks to beside
the tree. "Start a voyage on ticket 1234" is the kind of thing it is told.
It reads what the user points at, names the voyage, and starts it with
`armada new <name> -- <text>`: the admiral then has a name and the
user's words from its first turn. It answers questions about the fleet
from `armada status`, the voyages' folders and their branches.

It also pauses, archives, resumes and forgets voyages, and only on the user's
word: the ones they name, or the ones that fit a rule they give. "Pause every
voyage that is finished and pushed" is checked voyage by voyage, against the
tree, git and the PR, before any is paused, and the governor then says which it
paused and which it left, and why. What a word of the rule means, such as
"finished", it judges itself, and it says how it read the rule. A pause loses
no work, see A voyage's life, but it cuts off a turn under way. So the governor
pauses by a rule with `armada pause --idle`, which leaves such a voyage open,
see Commands, and without it only what the user named. An admiral that waits
between turns keeps no voyage open, so a pause by a rule may end a command that
it runs in the background, such as one that watches CI.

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

**Quick voyages.** Every change to the files git tracks is a voyage, so that
none goes unseen. A change the user asks the governor for is a quick voyage,
and the asking is the go to branch, edit, commit and record it; "start a
voyage" is a regular one. The governor works in the main checkout, on a
branch of its own, and makes the voyage afterwards. Its guide says, in order:

1. `git status` first. With changes in the checkout that are not committed,
   the governor names the files and asks, before it makes a branch or edits:
   leave them, and they come along to the new branch untouched; stash them,
   with `git stash push -u -m <name>`, brought back only on the user's word,
   by applying and dropping the entry found by that name, never by a bare
   `git stash pop`: the stash is the whole repo's, the voyages' worktrees'
   too, and another session's entry may be on top; or commit them, on the branch the checkout is on, with a message the user
   agrees to. The user may say something else.
2. A change that belongs to the quick voyage whose branch the checkout is on
   goes on that branch: it is recorded already, so the governor does not run
   `armada record` again, and brings the voyage's `summary.md` up to date.
   Another gets a new branch from the default branch,
   `git switch -c <name> <default>`, and the governor says that the earlier
   one waits on its branch. The branch is named by a voyage's rules, as it
   becomes the voyage's name.
3. It edits, runs the checks, and commits only the files it changed itself,
   by name. A file that still has the user's uncommitted changes it does not
   touch without asking again: `git add` would take them into its commit.
4. `armada record --base <default>` records the branch the main checkout is
   on as a quick voyage: the folder and `voyage.json`, with `"quick": true`,
   the branch, the base and no worktree, named as the branch is. It makes no
   branch, no worktree and no agent, and prints the voyage's name and folder.
   It refuses the default branch, a branch with no commits that its base
   lacks, which would read as landed, a branch that a voyage has already, a name
   a voyage cannot have, and a checkout on no branch. The base is a local
   branch: the tree's mark compares with it, and landing moves it, while a
   remote's branch is the remote's, which a fetch into its name would hide
   behind a local branch of that name. So it refuses another, and says how to
   make one, such as `git branch stable origin/stable`. Without `--base` the
   base is the local default branch, which git knows from `origin/HEAD`.
   Without `origin/HEAD` git would guess the branch the checkout is on, which
   is the change's own, so `record` refuses without `--base` there, and the
   guide gives it every time: the governor knows the branch it branched
   from. Anyone may run it, from a shell too.
5. It writes `summary.md` in the voyage's folder: the user's words in quotes,
   what changed, the commits, and that the change waits on its branch, and
   keeps it so as the voyage goes on.
6. It stops, with the checkout on the branch, and says so.
7. "Land it" moves the default branch to the voyage's branch, locally:
   `git switch <default>` and `git merge --ff-only <branch>`. The governor
   sees first, with `git merge-base --is-ancestor <default> <branch>`,
   whether the branch fast-forwards, and switches only when it can land: a
   landing that cannot go through leaves the checkout on the branch it was
   on. When the default branch has moved, the branch is rebased on it first, which git
   refuses with uncommitted changes in the checkout: the governor asks about
   them first, as before a change. With none left, it switches to the branch,
   `git switch <branch>`, rebases it, runs the
   checks again and lands. When the user leaves them, it stops and says that
   the branch is behind, and that the user can land it or have it opened as
   a PR. On a conflict it aborts the rebase, stops and tells the user. The
   checkout is left on the default branch.
8. "Open a PR" pushes the branch and opens one, which the governor records
   with `armada pr --voyage <name>`. A quick voyage that is a PR lands
   through the PR: on "land it" for one the governor says so, and neither
   rebases nor fast-forwards, as the rebase would rewrite pushed commits.
   When it learns that the PR is merged, it brings `summary.md` up to date.
9. When git refuses, the governor stops and says what git said, and changes
   nothing to get past it.

When one turns out large the governor says so and asks. Armada has no
command that branches, commits or lands: the guide names git's. A governor
that makes a branch and does not run `armada record` leaves a change that
the tree does not show: the guide is all that stands against it.

A quick voyage has the states of any voyage, and nothing makes a worktree or
an agent for it, in any state: archiving removes no worktree, and resuming
makes none. The main checkout is no voyage's worktree, so a command run
there acts on no voyage unless `--voyage` names one. `armada rename` works
only in a voyage's worktree, and so on no quick voyage, whose name is its
branch's. Deleting a voyage whose branch a checkout is on, as the main
checkout is on a quick voyage's until the user says otherwise, is refused,
with a line that says to switch first: git deletes no such branch.

A landed quick voyage stays open until the user pauses and archives it, as
any voyage. The governor is busy while it makes one, and its conversation
fills faster, so it is ended more often. What git does not track, such as
`.armada/roles/`, the governor changes where it is, when asked.

Where git does not know `origin/HEAD`, a regular voyage starts from the
branch the main checkout is on, so while that is another than the default
one the governor names the voyage's base itself.

Armada knows no ticket system, and no other place a change comes from.
The governor reads a ticket with whatever tools its session has, the
user's connectors among them, which is why its file names no tools. What
a repo wants it to know, such as how voyages are named there, goes in
that repo's `governor.md`.

Its session's id is in `.armada/governor.json`. The session starts the first
time the governor is opened, and is told to run `armada guide governor`. One
that has no process, as after a restart, shows as stopped, whether Claude Code
still lists it or not, and opening the governor brings it back from its
transcript, idle and with its conversation. Pausing it, with `p` on its line
or `armada governor --pause`, stops the session, closes its pane, hides its
shell and keeps the record, so that opening it brings the same conversation
back. Ending it, with `d` on its line or `armada governor --end`, removes the
session, closes its pane and its shell and removes the record: the next governor
is a new session that knows only its guide. That is how a conversation grown
long is left behind. As a voyage is paused before it is deleted, a governor
whose session runs is paused before it is ended: ending one that runs is
refused. One command at a time starts the session, pauses it, brings it back or
ends it: the others wait, and then look again.

**An old guide.** The governor outlives new builds and edits of its role file,
and follows the guide it has read. `governor.json` holds the mark of that
guide: the start of the SHA-256 of what `armada guide governor` printed, twelve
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

  readme-typo · quick · on its branch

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
tab, whoever opened it. A shell counts as such a pane, and a hidden one does
not. So a voyage opened there with `armada open` has the mark, and one whose
panes the user closed has not. The screen asks Rex at each refresh and after
each action. When Rex fails, or does not answer within a second, nothing has the
mark, and the tree is drawn and refreshed all the same. `armada status` has
neither the mark nor the two columns.

The tree has three sections. **TODAY** holds the open and paused voyages that
changed today, and **OLDER** the other open and paused ones. A voyage changes when it is
created or renamed, when a letter is sent or read or an agent told of one,
when `armada pr` is run on it, and when it is paused, resumed, forgotten or
brought back. In these two, voyages are sorted by name, so the ones that
share a prefix before a `/` sit together, and an empty line parts them. A
voyage's line shows its full name. A paused voyage has no heading of its own:
it stays in its place, as one line with its name and `paused` where a pull
request would stand, and nothing else, neither its agents nor its PR. A
quick voyage keeps its marks there: `<name> · quick · on its branch  paused`.

**ARCHIVED** comes last, with the archived voyages, the one that changed last
first: mostly the one archived last. An archived voyage is one dim line with
its PR and without its agents; Enter on one resumes it, unless it is quick.
More than nine of them fold into their heading, which says how many they are,
such as `ARCHIVED (14)`. Enter on it shows them, and Enter again folds them.
The screen starts with them folded, a filter shows those it lets through, and
`armada status` shows them all. A forgotten voyage is in no section, see A
voyage's life.

**A quick voyage** reads `<name> · quick` in dim after its name, and
`<name> · quick · on its branch` while its branch has commits that its base, a
local branch, lacks: it has not landed there. A merged PR does not clear the
mark, as the local base gets the commits when the user pulls, and never by
hash after a squash. Git says so at each refresh, one call for each quick
voyage, and when git fails the line has no mark. Its PR stands after it, in
the column of the others, or two spaces after a line longer than the names. It
has no agent lines: Enter on it shows the governor, its agent, beside the
tree, and resumes nothing, whatever the voyage's state.

A section without voyages is not shown. A heading cannot be selected, but
for the one of archived voyages that fold.

Over the sections stands the governor's line, with its state in the agents'
column: not started before its first session, and then working, idle, awaiting
you or stopped. It has no agents to go by, so between turns it is idle, unless
Claude Code says that its last turn ended with a question: one that Claude
Code sums up otherwise shows as idle. It reads `governor`, in lower case as
the roles are, and stands where a voyage's name does, bold as one is. After
its state it says `old guide` when its guide has changed since its session
read it, see The governor, and then shows its unread letters, as an agent's
line does. Enter on it shows the governor beside the tree, where a voyage
would be shown: it starts the governor's session the first time, and brings a
stopped one back. `g` does the same from anywhere in the tree. `p` on it
pauses the governor and `d` ends a paused one's session, each after a
question; `p` on a paused governor, and `d` on one that runs, ask nothing, and
the line under the tree says why. `s` and `c` act there on the main checkout,
see below, and `a` and `f` do nothing. The tree opens with the first voyage
selected, and with the governor when there is no voyage.

The filter's line stands under the governor's, over the voyages, as it filters
them and not the governor. `/` starts the filter, and the tree follows every
key typed. It keeps the voyages whose name holds the filter's letters in their
order, though not side by side, in either case: `apr` finds `api/rate-limit`. A
pull request is found by a piece of it as it stands: `128`. A space parts the
text, and each part must be found: `apr 128`. The voyages kept have all their
agents and keep their order, and the line says how many are left:
`/ api  2 of 4`. When none is left the tree says so. While the filter is typed
the letters are text, so only up and down move, as on the tree, and right and
left do nothing; Enter keeps the filter and gives the keys back to the tree,
and Esc clears it. Under a kept filter Esc clears it before it quits, and
before that the line that says how the last action went, see below. A refresh
keeps the filter. A voyage started with `n` that the filter would hide takes
the filter away, so it is shown. The governor's line stays whatever the filter
says. `armada status` has no filter.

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
- Each state has a mark before it, so the states are told apart without their
  colours: `●` working, `○` idle or not started, `◆` awaiting you, `■`
  stopped. An agent that waits for the user stands out by colour too. The
  voyage's own line has no mark for it.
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
`armada resume` does, and then shown, but a quick voyage, which is never
resumed and stays as it is. Enter asks nothing, also on an archived voyage:
making the worktree again loses nothing. While it works, the line under the
tree says "Opening <name>…", or "Resuming <name>…" when the voyage is resumed
first, as that takes seconds. The line goes by less than the resume does: of
the agents besides the admiral it counts only those with unread letters. So
when the one that does not run has read its letter and owes an answer, the
voyage is resumed and the line still says "Opening <name>…". Enter is no
action: it runs beside one, so that a voyage can be shown while another is
paused, and both are then said, a line each. One voyage is shown at a time:
Enter does nothing until the one before is shown. On a voyage whose agents run
it only shows them:

```text
┌─────────────┬────────────────────┬──────────────┐
│ armada tree │ admiral            │ mutineer     │
│             │                    ├──────────────┤
│ ▸ voyage a  │                    │ surveyor     │
│   voyage b  │                    │              │
└─────────────┴────────────────────┴──────────────┘
```

The tree keeps a fifth of its pane when the first pane opens, and the border
is the user's to drag from there. The tree fits whatever width it has: a
line that is too long is cut with an ellipsis, and the keys and messages
under the tree wrap. A tree taller than its pane scrolls to the selection, and to the
lines under it that are its own, as a voyage's details in verbose mode: the voyages do, under
the governor's line and the filter, which stay where they are. In a pane too
low for those and a voyage's line, the governor's line scrolls with the
voyages, under the filter.
The admiral has the left of the rest, and the other agents share the right,
top to bottom. One voyage is shown at a time: Enter on another voyage closes
the panes of the one shown and opens the new one's. The governor takes a
voyage's place in the same way, in one pane, and a voyage takes the
governor's. An agent's pane is a view of a session, so closing it stops nothing,
and opening it again shows the whole conversation. A shell ends with its pane,
so it is hidden where the agents' panes close, see below. Only panes Armada
labelled are closed or hidden: the user's own panes in the tab are left alone.
So is the pane that Armada itself runs in, whatever its label, when others make
room or the tree quits: a pause typed in the voyage's own shell hides it, and an
archive closes it. On a voyage's line Enter focuses the admiral, on a quick
voyage's it shows the governor, and on an agent's line, which right steps onto,
that agent.

`s` shows the voyage's shell among its panes and focuses it: the user's own
shell, in the voyage's worktree, right of everything of the voyage, as high as
all of it and with 30 percent of its width.

```text
┌─────────────┬──────────────┬──────────────┬─────────────┐
│ armada tree │ admiral      │ mutineer     │ shell       │
│             │              ├──────────────┤             │
│ ▸ voyage a  │              │ surveyor     │             │
│   voyage b  │              │              │             │
└─────────────┴──────────────┴──────────────┴─────────────┘
```

Everything of the voyage is the smallest part of the tab's layout that holds all
of its panes there: one pane, or the split around them. So a pane of the user's
own beside that part is left out of it, and one that the user opened among the
voyage's panes is in it.

A voyage has one shell in a Rex session: `s` again goes to it. Armada looks only
in the Rex session it runs in, so in another one `s` opens a second. With
nothing of the voyage shown it takes the place of what is beside the tree, as a
voyage does, and the first agent's pane then opens left of it, with 70 percent.
Agents that open later open beside or under the voyage's other agents, so left
of the shell too. Enter and `s` leave a shell that is shown where it is. `s`
resumes nothing and starts no agent: a paused voyage stays paused, and Enter
then puts the agents beside the shell. A shell is no agent's pane: Enter focuses
the admiral, and when a letter starts an agent, a tab that shows only the
voyage's shell gets no pane.

A shell is hidden, and what runs in it goes on, wherever the voyage's panes
close: when another voyage or the governor is shown, on `n`, on a pause and on
quitting the tree. It comes back when the voyage is shown again, or on `s`,
from whatever tab of the Rex session it was hidden in. Of what Armada does
only an archive closes it, and ends what runs in it, as its worktree goes
then. An archive from another Rex session does not see the shell: it says
nothing of it, and leaves it running without its worktree. `s` on a voyage
that is being archived waits for the archive, and then says that the voyage is
archived. A hidden shell is one that is not in its tab's layout but floats
over it, so one that the user floated is treated the same. It stays in the tab
it was hidden in, and ends when the user closes that tab. When the last other
pane of the tab ends, Rex shows it again.

On the governor's line `s` shows a shell in the main checkout, right of the
governor's pane with 30 percent when that is shown, and starts no governor. It
is hidden and comes back as a voyage's is, also when the governor is paused, and
is closed when the governor's session is ended.

`c` copies the absolute path of the voyage's worktree, or on the governor's line
of the main checkout, and the line under the tree says `Copied <path>`. It asks
the terminal to, with OSC 52, in Rex and outside it, and cannot know whether the
terminal did. On a quick voyage and an archived one, which have no worktree, `s`
and `c` say so and do nothing, and so does `s` when the worktree's folder is
gone from the disk. On the heading of the archived voyages they do nothing.

`s` is no action either: like Enter it runs beside one, and while Enter on
a voyage or `s` opens something, neither does anything more. Opening the governor, with `g` or
Enter on its line, is an action, so it can run at the same time as either: `g`
and `s` pressed at the same moment have left the tree a sliver, with the shell
beside the governor. What `s` or `c` has to say while an action runs stands
under the line that names the action, until the action ends.

Keys: up and down (or `k` and `j`) move over the governor's line, the voyages'
and the heading of archived voyages that fold, and pass over the agents' lines
as over the headings. Right (or `l`) on a voyage's line steps into the voyage,
onto its first agent's line, and left (or `h`) on an agent's line steps back
out onto its voyage's. On other lines they do nothing, as on a voyage's line
with no agents' lines under it: a paused, archived or quick voyage's. On an
agent's line up and down move over the agents of its voyage and stay among
them: up on the first and down on the last do nothing, and only left steps
out. So right and left change between the voyages and a voyage's agents, and
up and down never do. Only right steps into a voyage: a refresh keeps the
selection on an agent's line, but neither a refresh, a filter nor a new voyage
puts it on one. On an agent's line `s`, `c`, `p`, `a`, `f` and `d` act on its
voyage. Enter, `s` and `c` as above, `/` filters, `n` starts a voyage, `p`
pauses the selected one, `a` archives it, `f` forgets it, `d` deletes it, `g`
opens the governor, `v` turns verbose mode on and off, `q` or Esc quits. Under
the tree they stand in three groups, a line each, with a label in front: `nav:`
for getting around, `↑↓←→ move` for all four arrows, verbose mode and quitting,
`governor:` for the governor's keys, `g open · s shell · c path · p pause · d
end`, when the tree has a governor, and `voyage:` for the voyages' in the order
of their lives, with deleting last. The keys start in one column, after the
longest label, and a group that is too long for the pane wraps within itself,
under its first key. While the screen has news of an update, `u` goes through it
with Claude and Esc puts it away, see Updates. `n` starts a voyage at once, from
the default base, without a name and with no letter for the admiral: it asks for
nothing, as the admiral names the voyage when the user has said what it is for.
A voyage is given a name from the start with `armada new <name>`. In Rex a new
voyage is shown at once, as Enter would show it, with the admiral's pane
focused; so is a resumed one. `p` asks first, "Pause <name>? Its agents stop.",
and only `y` pauses. `d` asks too, with the question `armada delete` puts, and
`a` with the one `armada archive` puts. A key on a voyage in the wrong state,
such as `p` on an archived one, asks nothing: the line under the tree says which
step comes first. `f` asks too, "Forget <name>? It leaves the tree, and nothing
is deleted: armada forget --undo brings it back.", though forgetting loses
nothing: a voyage that leaves the tree by a slip of the key is hard to see. One
action runs at a time; the line under the tree says what is under way, and then
how it went, with `✓` in front when it went well and `✗` when it did not, and an
empty line before the keys. Esc takes that line away, before it clears a filter,
hides the news or quits, and while the line is there the keys say `esc clear`
and `q quit`. Quitting closes the agents' panes beside the tree, the governor's
too, as they belong to it, hides the shells there, and stops no session. Panes
that `armada open` made from a shell stay until the user closes them.

`v` is verbose mode. The lines of keys under the tree become a list, a line
or a few per key, of what it does, whether it asks first and what is kept.
Enter, `s`, `c`, `p` and `d` are explained for the selected line, as they do
other things on the governor, and Enter on the heading of archived voyages. Each
voyage gets dim lines under its own, before its agents, and each agent says
how long it has been in its state:

```
  step-back        PR #8
  │  261218-132328 · 3 days old · PR merged, checks pass
  │  2 files not committed · 1 commit not pushed
  ├─ admiral       ◆ awaiting you   2h00m
  └─ shipwright    ■ stopped        5m
```

The first line is the voyage's id, which names its folder
`.armada/voyages/<id>/`, its age, from the time in its id, and its pull
request's state, draft, open, merged or closed, with its checks: pass, fail
or running. The second is what its worktree holds that is not committed, and
how many of its commits no remote has: ahead of its upstream, or, without
one, not on any remote, also when another local branch or a tag has them,
and nothing in a repo without a remote, where that would be the whole
history. That is not what delete counts: it counts what no other branch,
remote branch or tag has. With nothing of either it reads `clean, all pushed`.
A branch that was never committed on has no commit missing from a remote
either, as it still stands on its base, so there the line says `no commits
yet` in place of `all pushed`: what its worktree holds is all there is of the
voyage's work, and archiving would lose it.
What is not known is left out, never guessed and never an error: a voyage
without a pull request has no PR part, an archived one no second line, nor
a quick one, which has no worktree: the main checkout is the user's, and its
mark says whether its branch waits, and
the PR part waits for `gh`'s answer, and stays out when `gh` is missing or
fails. An agent's time in its state counts from when the screen saw the
state change. For an agent the screen finds in its state when it starts, the
transcript says it where it can: for one between turns, from the end of
its last turn; for one in a turn, from its last prompt, or for a role at
work from when it was told of its letter.
A stopped agent shows its time once the screen has seen it stop. Without
verbose mode only a role at work says for how long, as before. The governor
gets its time in its state and nothing more. The detail lines cannot be
selected, and the filter works as before. Only `v` leaves verbose mode: Esc does
as it does without it, clearing a filter, putting news away or quitting,
and `?` does nothing. The tree takes the room first, as it does with the
short lines of keys, and the list of keys gets what is left: cut where it
ends, with a last line `…` that says so, or, when that leaves no line of
it, the short lines of keys in its place. The screen starts without
verbose mode, and `armada status` never shows it.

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
panes, Enter attaches the terminal to the selected agent, or to the governor,
with `claude attach`, and leaving the session returns to the tree. `s` opens
nothing there, and says that a shell pane needs Rex. Enter resumes a voyage
there that is paused or archived, or whose admiral or an agent with unread
letters does not run, but not one whose agent only owes an answer. A voyage
that it resumes is not attached: Enter again does that.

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
- **`enabled`:** `true` or `false`. Without it the role is on. A role that
  is off is as one whose file is missing, see below. Any other value is an
  error that names the file and the line, and so is the line in
  `admiral.md` or `governor.md`, which cannot be turned off.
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
  admiral's list. It is written to the admiral and names no other role, so
  that a role is usually added or removed with its own file alone.

The settings are optional, and a file without the `---` lines is all guide. A
settings line that starts with `#` is a comment. A line that is not `name:
value`, or a setting Armada does not know, is an error that names the file and
the line. A role's name is its file's: lower case letters, digits and `-`, but
not `shell`, see Rules.

The files are the roles: Armada has no others. A set-up writes nine, each with
its `model` line commented out with a `#`, so they run on the user's default
until the user removes the `#`, and the seven roles of a voyage with an
`enabled` line: `true` for all but the watch, which comes turned off with
`enabled: false`. From then on the files are the user's. A file
that is removed is a role that is gone, and without `admiral.md` no voyage
starts. `armada init` writes a deleted one again, as that is asking for it.
Asked for a role that has no file, Armada says so: for one it comes with, that
`armada init` writes it again, and for any other, the roles there are.

**Turning a role off.** `enabled: false` keeps a role's file and leaves the
role out: the admiral's list does not show it among the roles it can write to,
and names it only in the line of those turned off, `armada send` to it is
refused with the file whose `enabled: true` turns it on, and nothing starts or
continues its agent, so `armada resume` leaves it stopped and names it as for a
role that is gone. Its guide still prints, and `armada role ls` lists it as
turned off. An agent of the role that works when it is turned off is not
stopped: it ends its turn, and its letters to the admiral arrive. Armada keeps
nothing more of it: the file is read when an agent would start or continue.

One of the nine is `governor.md`, the governor's guide. It is a role file in
its form, and may name a model and tools, but it is no role of a voyage: it
gets no work from an admiral, and the admiral's list leaves it out. Without
it the governor does not start, and Armada says that `armada init` writes it
again. Armada uses nothing from `~/.claude/agents/` and no skill.

A change to a role's file counts from the next time Armada starts or
continues the role's agent: its model and tools are given on every start
and every resume, and a new guide is read by an agent that starts. An agent
that has read its guide keeps it.

**The guide.** An agent's first message tells it to run `armada guide`, the
admiral, or `armada guide <role>`, and to follow it. The admiral's ends with a
list Armada adds, of every other role with its description, and under it the
role's `## For the admiral` section when it has one, so a new role is known to
the admiral without an edit to the admiral's file. A role turned off in its
file is not among them: a line after them names the roles turned off, sorted,
and there is no such line when none is. When no role is on, the list says so in
place of its head, and only that line follows. Where a description and a
section do not settle whether a role fits the work, or what it will not do, the
admiral reads the role's guide with `armada guide <role>` before it writes to
it. Every guide but the admiral's and the governor's, which have their own,
ends with how letters are read and written, which Armada adds too: so a role
the user writes knows it. The guides Armada comes with are in
`internal/role/defaults/`, and that section in `internal/role/letters.md`.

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
settles with the user how the role fits: where in the work it comes, what a
letter to it holds and what the admiral does with its result, all in the
role's `## For the admiral` section, and that no guide names another role.
`admiral.md` names none, so a role is usually added or removed with its own
file. Where two roles overlap, their guides and descriptions say which does
what.

**Permissions.** Every agent starts in the user's default permission mode, with
its role's tool list as the fence: the lookout, mutineer, surveyor and watch
Armada comes with have no Edit or Write. An agent that stops on a prompt shows
it in its pane, and the tree marks it. The guides' rules against changing live
systems are not enforced. The tool list covers Claude Code's built-in tools
only: an agent still has the user's MCP tools, and one with Bash can write
files whatever the list says. The governor has no tool list, and is let edit in
the main checkout, see What Armada relies on.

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

**Renamed roles.** Three roles Armada comes with had other names before:
the mutineer was `challenger`, the shipwright `implementor` and the surveyor
`reviewer`. Before it looks at a renamed role, an update brings what the repo
has under the old name to the new one, when `armada.json` has marks for the
old name and none for the new:

- The marks move to the new name.
- A file with a mark moves to `roles/<new>.md`, and is kept as it was in
  `before/` under its old name. The update then goes on as for any role: it
  replaces the file when nobody changed it, merges into it when the user did,
  and leaves it as it is, under its new name, on a conflict or a mark with no
  copy.
- A file without a mark is the user's and stays where it is. The new default
  is written beside it, as a role new to the repo.
- A file the user deleted stays deleted, as the marks moved.
- When `roles/<new>.md` is there already, nothing moves.

The entry for a file that moved has `"was"`, its old name, and the news says
it: "This build of Armada renamed challenger.md to mutineer.md and replaced
mutineer.md with its new default." Nothing changes in the voyages: an agent
started under an old name runs on and writes letters as before, and
`armada send` to an old name fails as to any role that is not there, with a
list of the roles that are. `armada resume` restarts the others and names the
one whose role is gone. This is a stopgap, see Known issues and follow-ups.

**When.** The screen updates when it starts, before its first load, and `armada
init` updates when it is run. No other command does, so no agent changes a role
file by calling Armada. For the agents that run, an update is as any change to
a role's file, see Roles.

**What is kept.** An update keeps the files it changes, as they were, in
`.armada/updates/<id>/before/`. `<id>` is the time, as a voyage's. What it
did to each file, with the marks of the defaults, is in `armada.json` until the
user has read the news.

**The news.** `armada.json` holds the last update that changed files until the
user has read it. While it does, and while a file waits, the screen says in a
line over its keys what the build did, such as "This build of Armada replaced
admiral.md with its new default and merged a new default into surveyor.md."
Of a role new to the repo it says that it wrote the file: "This build of
Armada wrote lookout.md, scribe.md, swabbie.md and watch.md." `u`
opens Claude Code in the screen's terminal, in the main checkout, to go through
it: what is new in each default, whether a merged file still reads well, the
files that wait, which it merges with the user, which files have a section on
letters besides the one Armada adds, and whether the governor follows an old
guide. It changes a role file only with the user's yes. When it ends the news
is read, and the screen says only what still waits. Esc puts the news away
without the session, and reads it too. The session is on offer after every
update that changed a guide, also one that went without a hitch: it is how the
user learns what changed. From a shell, `armada init` says the same line and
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
| `armada role ls` | Lists the roles with their model, tools and description, a role that is turned off as such, and for a file that follows a default whether it is unchanged or changed. |
| `armada role edit` | Opens Claude Code in the terminal, in the main checkout, to change, create, rename or remove a role with the user, see Roles. When the session ends Armada reads every role file. It names what is wrong with one, and a role without a description. When a file changed while a voyage is open it says that the agents under way keep the guide they have read, and when the governor's guide changed it says how the governor gets the new one. |
| `armada new [name]` | Creates the voyage: worktree, folder, and the admiral. `--base` and `--branch` name another base and branch than those under State. Text after `--` is the voyage's first letter, to the admiral. More than one word before the `--`, and a `--` with no text after it, are refused. |
| `armada record [--base <branch>]` | Records the branch the main checkout is on as a quick voyage, once its change is committed: the folder and `voyage.json`, named as the branch is, with no worktree and no agent. It prints the voyage's name, branch, base and folder. See The governor for what it refuses, and why `--base` is needed without `origin/HEAD`. |
| `armada governor` | Makes sure the governor's session runs, see The governor. In Rex it then shows the governor to the right of the pane it is run in, in place of a voyage shown there, and focuses it; elsewhere it says how to attach. It says when the governor follows an old guide. `--pause` stops the session and keeps it, and `--end` ends a paused one's session, so that the next starts anew. |
| `armada open <name>` | Shows the voyage in panes to the right of the pane it is run in, as Enter does in the screen, and focuses the admiral; for a quick voyage it shows the governor, and resumes nothing. Another voyage that is paused or archived, or whose admiral or an agent that owes a letter does not run, it resumes first, without a question, and says what the resume did. Outside Rex it fails, and says that panes need Rex. |
| `armada pause <name>` | Pauses the voyage, see A voyage's life. With `--idle` it refuses, changes nothing and names the agents when one has a turn under way or about to start: one that works, one on a permission prompt or another question in the middle of a turn, and one that is about to start, see Letters. |
| `armada resume <name>` | Brings a voyage back after a restart, or opens a paused or archived one again, making its worktree again when it is missing, see A voyage's life, and says which agents it restarted. It refuses a quick voyage, which has nothing to bring back. In Rex it then shows the voyage, as `armada open` does, unless the governor runs it: the voyage would take the governor's place. |
| `armada archive <name>` | Archives a paused voyage, see A voyage's life. It says what would be lost and asks; `--yes`, or `-y`, skips the question. Without either, and with no answer, it archives nothing. |
| `armada delete <name>` | Deletes an archived voyage for good, see A voyage's life. It says what would be lost and asks; `--yes`, or `-y`, skips the question. A voyage whose branch a checkout is on is refused, with a line that says to switch first. |
| `armada forget [name]` | Takes a paused or archived voyage off the tree, see A voyage's life. Without a name it lists the forgotten voyages. `--undo <name>` brings one back. |
| `armada status` | Prints the tree, with the governor's line first once the governor has a session or an unread letter, then each worktree of Armada's that no voyage has, in a voyage's folder or in `.armada/worktrees/`. `--json` for scripts: the voyages but the forgotten ones, without the governor and those worktrees. There an agent on a permission prompt, or on another question in the middle of a turn, has `"onPrompt": true`, and a quick voyage has `"quick": true`, with `"onBranch": true` while it waits on its branch. |

For the agents. Inside a voyage's worktree the worktree names the voyage:

| Command | Does |
| --- | --- |
| `armada guide [role]` | Prints a role's guide from its file, followed by how letters are read and written. Without a role it prints the admiral's, followed by the roles it can write to and their descriptions, each with its `## For the admiral` section under it: every role but itself, the governor and those turned off, and then a line that names those turned off, when there are any. A role's own guide leaves that section out. The governor's is printed as it is. When the governor's own session asks for the governor's guide, Armada notes which guide it read, see The governor. |
| `armada send <to> <file>` | Files a letter to a role, the admiral or the governor, and tells it so, see Letters. `-` reads the letter from stdin. `--voyage <name>` names the voyage from outside its worktree. A letter to a role or the admiral of a quick voyage is refused: it has no agents of its own, and is the governor's. It prints the letter's number, where it is and what was done with its reader. If a role does not start or continue, the letter stays in the inbox and Armada says so. A role that is started gets its pane where a tab shows the voyage; continuing closes the pane an agent had, so Armada opens it again in the same place. |
| `armada inbox` | Prints how many unread letters the caller has, and then the letters, each with its number, its writer and where it is, and marks them read, see Letters. With none it says so. |
| `armada rename <name>` | Gives the voyage a name. The branch follows, unless the user chose it with `--branch`: then only the name changes. When the branch would follow and is pushed already, or has a PR, the rename is refused. The voyage's panes get their new labels. The folder and the worktree stay where they are. Armada reads the branch from `voyage.json`, not from git, so the admiral's guide says to change the name and the branch with this command only, and the guides of the roles it directs leave the branch alone. |
| `armada pr [number]` | Records the voyage's pull request, so the tree shows it. Without a number it looks up the branch's PR with `gh`. `--voyage <name>` names the voyage from outside its worktree, as the governor does for a quick one. |
| `armada stop <role>...` | Stops the named agents in the middle of their work, for when the user calls something off. The next letter to one continues the same conversation. A name that is no agent of the voyage is refused, and so are the admiral and the governor: none of those named is stopped then. |
| `armada wait` | Returns when the caller has unread letters, when an agent waits on a permission prompt or another question in the middle of a turn, or when nobody else is at work, see Letters. |

The governor, in the main checkout, runs `armada guide governor`, `armada
inbox`, `armada send --voyage <name> admiral -`, and for the user `armada
status`, `new`, `pause`, `archive`, `resume` and `forget`. For its quick
voyages it runs `armada record` and `armada pr --voyage <name>`.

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
      summary.md      # and what came of it all, when the voyage is done
      letters/
        <to>/         # an agent's inbox, the governor's among them
          <number>-<from>.md   # a letter, put here by "armada send"
      locks/          # Armada's own: the locks of the voyage and its agents
      worktree/       # the voyage's git worktree, where its agents work
  worktrees/
    <id>/             # an older voyage's git worktree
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

`voyage.json` holds the voyage's name, branch, base, worktree, which a quick
voyage has none of, PR number,
whether it is quick, its `state`, which is `open`, `paused` or `archived`, and
whether it is forgotten;
the number of its newest letter; and
per agent the session id, the newest letter it has read, the voyage's newest
letter at that time, the newest letter it was told of, and when it was told.
The governor has such an entry too once it gets a letter, without a session
id. What a letter says, who it is from and who it is to is in its file
alone. `armada status --json` has the `state` too.

A `voyage.json` from before `state` says `"closed": true` instead, and is
still read: such a voyage is paused while its worktree is there, and archived
when it is gone. `closed` is never written again: the next command that writes
the record writes `state` in its place. A step of its life, from archive to
delete and resume, writes the `state` it read before it makes or removes the
worktree, so that the step does not change what it reads. This is a stopgap,
to go when the upgrader comes, see Known issues and follow-ups.

The worktree is `.armada/voyages/<id>/worktree/`, on the voyage's branch, and
`voyage.json` records the path. So a voyage is one folder and a branch. An
older voyage may still have `.armada/worktrees/<id>`: it keeps the path its
`voyage.json` records, and nothing moves it. Every worktree in either place is
Armada's, and a new voyage takes no id that a worktree left behind in
`.armada/worktrees/` has.
Neither the worktree nor the folder carries the name, so a rename moves
nothing an agent was told about: Claude Code ties a session to the folder
it runs in, and a moved worktree could not be resumed.

The base, what the branch starts from, is the default branch of the remote
`origin` as git knows it (`origin/HEAD`). Where git does not know it, the
base is the remote's copy of the branch the main checkout is on, and in a
repo without a remote that branch itself. A quick voyage's base is the local
default branch instead: the local branch of `origin/HEAD`'s. `--base` names
another. It is a local branch, and `armada record` refuses another, and
refuses to guess where git does not know the default branch, see The
governor.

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
| Hand a running session a prompt | `claude --resume <session id> <prompt>` in a pseudo-terminal, in the session's folder | Prints "Sent your prompt" after about 3 seconds. Armada takes those words as the sign that it worked, and anything else within 20 seconds as a failure. A session in the middle of a command reads the prompt when the command is done and goes on with its work, or, by one agent's account, has the command moved to the background and reads the prompt during it. An idle one takes a turn. Hanging up then ends the command and leaves the session as it was. Not tried: a session attached in a Rex pane, one on a permission prompt, and one whose process Claude Code ended by itself. | 2026-12-17, 2.1.351 |
| Stop a session | `claude stop <id>` | Listed only with `--all`, with state `stopped`. A new prompt after `claude rm` continues the conversation. | |
| Restart a session | `claude rm <id>`, then `claude --bg --resume <session id>`, with no prompt | Listed again as idle, with its conversation and no new turn. | |
| A branch's PR | `gh pr list --head <branch> --state all --json number,state` | An empty list for a branch without one. | |
| A PR's state and checks | `gh pr view <number> --json state,isDraft,statusCheckRollup` | `state` is `OPEN`, `MERGED` or `CLOSED`, and `isDraft` tells a draft. Each check run has a `status`, `COMPLETED` when done, and then a `conclusion`; a status context has a `state` instead. gh writes hints to standard error, which is no part of the answer. | 2026-12-19, gh 2.107.0 |
| Edit in a voyage's worktree | The same setting, with `claude --bg` started in the main checkout | The session writes and edits files in a voyage's worktree. | 2026-12-20, 2.1.353 |
| A quick voyage on its branch | `git --no-optional-locks rev-list --count refs/heads/<branch> --not <base> --` | The commits that the branch has and its local base lacks: none once it has landed there. The branch is named in full, as git takes a bare name for a tag of the same name. | 2026-12-20 |
| A worktree's work | `git --no-optional-locks status --porcelain=v2 --branch` | One command: a line for each changed or new file, and `# branch.ab +<ahead> -<behind>` when the branch has an upstream. Without one, `git --no-optional-locks rev-list --count <branch> --not --remotes` counts what no remote has. A plain `git status` refreshes the index and takes `.git/index.lock` to do it: every 3 seconds that made one in six of an agent's `git add` fail. | 2026-12-19 |
| When a session's turn started, or its last turn ended | The last line of `projects/<folder>/<session id>.jsonl` under Claude Code's folder that is a prompt, or a turn's end | A prompt has `"type":"user"`, no `isMeta`, and text for its `message.content`, as a string or in blocks of type `text`; a tool's result is a user's line too, with blocks of type `tool_result`. A letter handed to a session is a prompt like any other. A turn's end has `"type":"system"` and `"subtype":"turn_duration"`. Claude Code goes on writing the file between turns, such as a `pr-link` line, and one governor's file was changed an hour after its last line: so the file's time of change says nothing. Armada reads the last 8 MB: a turn that started or ended before them has no time. Not made for others to read: what is not as expected is left out. | 2026-12-19, 2.1.353 |
| Whether a session has a process | `claude agents --json --all` | One with a process has a `pid` and a `status`; one that is `done` and has none has neither. So a session runs when it has a status. | 2026-12-17, 2.1.351 |
| After a reboot | `claude agents --json --all`, `claude attach <id>` | Sessions that had ended their turn are still listed as `done`, with no status and no process, and attaching shows the whole conversation. One that had been removed comes back from its transcript with the restart above. | 2026-12-16 |
| Shared worktree | Sessions started inside one worktree | Both write there; `claude rm` leaves the worktree. | |
| Who runs a command | `CLAUDE_CODE_SESSION_ID` in the environment | Claude Code sets it to the session's id for the commands a session runs, and its changelog says so. Who writes a letter, whose inbox is read and which guide the governor has read rest on it. | 2026-12-17, 2.1.352 |
| Whether Armada is in Rex, and in which pane | `REX_BLOCK` in the environment | Rex sets it to the pane's id in a terminal it opens, and `rex skill show` says so. | 2026-12-17 |
| Open an agent's pane | `rex split -b <block> --split=right --ratio <n> --label <label> ... -- claude attach <id>` | Claude Code's own interface in each pane. | |
| Find panes | `rex window ls --json`, with `-s <session>` for each session of `rex ls --json` | Tabs and panes with their labels. One call takes 0.02 s, so the screen makes one at each refresh. | 2026-12-17 |
| Find what a voyage's panes take of a tab | `layout` of the tiled layer in `rex window ls --json` | A tree: a part has a `block_id`, or a `split` with its `split_id` and the parts `before` and `after` its border. | 2026-12-23, Rex 1.0.1 |
| Open a shell | `rex api call -s <session> session.new_split <json>`, with the folder as `cwd` in the block's `options` | The user's shell runs in the pane, in that folder, as with `rex split`, which opens a pane beside a pane only. This opens it beside a split too, and takes the space from that alone: no other pane moves. | 2026-12-23, Rex 1.0.1 |
| The share a pane gets | `ratio` and `--ratio` | A first guess. The user drags borders, and Rex's app can balance the splits of a tab (`pane.balance`), which the server never does by itself: a tab of the user's stood at half and half between the tree and the admiral, with no border dragged. | 2026-12-23, Rex 1.0.1 |
| Close panes | `rex block close <block>...` | The sessions keep running. What else runs in the pane ends, also the command itself when it is run there. | 2026-12-22, Rex 1.0.1 |
| Hide a pane | `rex api call -s <session> session.float_block <json>`, then `session.set_layer_state` with `"state":"minimized"` | Rex's command line has no command for it. The pane leaves the tab's layout for a layer of its own. What runs in it goes on, and `rex window ls` lists it with its label, in a layer whose `kind` is `floating`. That listing names the session, as `session_id`. When the tab's last pane that is not hidden ends, Rex takes a hidden one out of its minimized state. So it does in a tab that is not the active one, when a pane that had the focus after the hidden one closes: Armada closes the agents' panes first and hides the shell last. Not seen: how the app draws a minimized layer. | 2026-12-22, Rex 1.0.1 |
| Put a pane back | `rex api call -s <session> session.move_block <json>` | Puts a pane beside another one of the session, also in another tab, whether it floats or not. `ratio` is the share of the part before the border. A pane with the focus keeps it. It takes no split to put the pane beside. There Armada opens a pane that sleeps for a minute with `session.new_split`, moves the shell next to it and closes it, so that the shell has its place. It is closed also when the move fails. | 2026-12-23, Rex 1.0.1 |
| Copy a text | OSC 52: `ESC ] 52 ; c ; <base64> BEL`, written by the screen | In a Rex pane the text is on the Mac's clipboard: `pbpaste` printed it. | 2026-12-22, Rex 1.0.1 |
| Relabel a pane | `rex block rename <block> <label>` | The pane is listed under its new label. | 2026-12-15 |
| Show a pane | `rex focus <block>` | Switches to the pane's tab and focuses it. | |

A background session started outside a worktree refuses file edits until it
has made a worktree of its own. Starting it inside the voyage's worktree
avoids that. The governor is started outside one, in the main checkout, and
makes the changes of its quick voyages there, on their branches, so it gets the
setting that lifts this, on every start and every resume. No voyage's agent
gets it.

`claude --bg` refuses to start in a folder Claude Code does not trust yet,
and says to run `claude` there once. Armada passes that message on. Trust
follows the repo, not the path: a session starts without a question in a
worktree of a trusted repo, in the voyage's folder at
`.armada/voyages/<id>/worktree/`, under `.armada/worktrees/` or outside the
repo. A new repo below trusted folders is refused, in its `.claude/worktrees/`
too. Last seen on 2026-12-18 in the voyage's folder, and on 2026-12-15 for the
rest.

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
- `internal/gh`: the GitHub CLI commands Armada calls.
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

- Long-lived seats with their own memory. The governor is long-lived, and
  knows only its guide and its conversation.
- Clearing out old updates and defaults: `.armada/updates/` and
  `.armada/defaults/` only grow, by a few small files per build.
- Changes to the layout of `.armada/`: the layout has a number and every
  command checks it, but no build has had to change the layout yet. See Known
  issues and follow-ups.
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
- How Rex's window draws a hidden shell, `c` from the tree in a tab on screen,
  and a shell beside real Claude Code sessions. On 2026-12-22 and 23 `s`, and
  what hides, brings back and ends a shell, were tried in a Rex session without
  a window, with a stand-in for Claude Code. There `c` said `Copied` and nothing
  reached the clipboard. From a Rex pane on screen a copy with OSC 52 did, but
  not one by `c`.
- The watch on a real event: a review, a comment, a merge or a close.
- A governor on its guide of quick voyages, beyond the trial. On 2026-12-21,
  with the build of a9e0df6, a session that had read the guide, in a scratch
  repo with no remote and an uncommitted change of the user's in the
  checkout, was asked for a typo fix. It ran `git status`, named the file and
  asked before it made a branch. On "leave them" it made the branch,
  committed its own file alone, ran `armada record --base main`, wrote
  `summary.md` and stopped on the branch, and the tree read
  `· quick · on its branch`. With the default branch moved, on "land it" it
  asked about the file again, and on "stash them" it stashed under a name,
  rebased, fast-forwarded and brought the summary up to date, and the tree
  read `· quick`. Not tried: "open a PR" and a merged PR, the answers
  "commit them" and something else, a rebase with a conflict, and a quick
  voyage paused, archived and deleted from the screen.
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
- **A course without a remote:** the course goes on to a push and a draft PR.
  Nothing has the admiral look for a remote first, or says where the course
  ends in a repo without one. Local by default, under follow-ups, would
  settle it.
- **A guide of a role turned off:** `armada guide <role>` prints the guide of
  a role that is turned off without a word that it is off. Should it say so?

## Known issues and follow-ups

What is known to be wrong, what stands in for something better, and what
is to come. A change that settles one takes it out in the same commit.

Bugs:

- **Resume from a background session in Rex:** `armada resume` ends on "no tab
  holds the pane Armada runs in" after it has resumed the voyage.

Stopgaps:

- **`"closed": true`:** a `voyage.json` from before the states is read as
  paused while its worktree is there, and as archived when it is gone (see
  State, and `read` in `internal/voyage/store.go`). It goes when the upgrader
  comes.
- **Renamed roles:** an update moves `challenger.md`, `implementor.md` and
  `reviewer.md` with their marks to their new names (see Updates, and
  `internal/update/rename.go`). It goes when the upgrader comes.

Follow-ups:

- **A watch keeps its voyage at work:** while it waits, `armada wait` cannot
  tell that another role's session died without a letter, so the admiral
  checks `armada status` itself, and `armada pause --idle` leaves the voyage
  open for the life of the PR (see When the admiral waits). A way to leave a
  waiting watch out of what counts as at work would settle both.

- **An upgrader:** numbered steps from one layout of `.armada/` to the next,
  run in order, each safe to run twice, keeping what it changes as an update
  keeps role files, and told in the news. A step never moves what a running
  session holds, such as a worktree an agent was started in.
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
- **A quick voyage made regular:** one that turns out large gets an admiral,
  who takes it from where the governor left it. Today the governor says so and
  asks, and a regular voyage is a new one.
- **A branch no voyage records:** the tree could flag a branch the main
  checkout is on that no voyage has, for a governor that did not run
  `armada record`.
- **More roles:** a pilot, which tries the build for real and edits nothing;
  a surgeon, which finds and proves a bug's cause and does not fix it; a
  navigator, which writes the plan so that the admiral only relays and
  decides.
- **Where the PR stands in the tree:** two columns after the longest name of
  any voyage, so a short name's PR stands far from it. It could stand in the
  states' column, with a longer name pushing only its own.
- **`armada forget` asks nothing:** the `f` key asks first, and the command
  does not.

Not tried for real since pause, archive and delete came (#9):

- The keys `p`, `a`, `d` and Enter in the screen, in Rex and outside it.
- Archiving a voyage whose session was left running.
- A step on a voyage with `"closed": true` that still has its worktree.

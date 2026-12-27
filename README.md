<p align="center">
  <img src="assets/img/logo.smaller.png" alt="Armada" width="440">
</p>

<p align="center">Tiny Rex-native TUI for Claude orchestration, with a web page for the browser.</p>

<p align="center">
  <img src="assets/demo/full-view.png" alt="Armada in Rex: the tree of voyages on the left, and beside it the open voyage's admiral, mutineer, shipwright, surveyor, lookout, watch, swabbie and scribe, each in a pane">
</p>

Armada lets you embark on multiple voyages in parallel, maintains a set of agents with different roles, each displayed in a separate Rex pane. You talk to the admiral, the admiral keeps the voyage's agents aligned. Beside the voyages sits a governor, who starts, pauses, archives, resumes and forgets voyages, makes small changes itself and answers questions.

## Why?

I had just started testing Rex while I was reading Steve Yegge's posts about his massive and particular agent orchestration, and I wanted to try to codify my way of working into something similar, albeit simpler.

So Armada became a small tool to standardise my workflow, while helping me keep track of all the work being done, see what the agents are doing, and easily switch between everything. My workflow is basically: create a plan, then challenge, implement and review it. This works great for most of my work, so this is the default workflow out-of-the-box.

It doesn't fit your needs? That's cool! Armada relies only on the "governor" (which you don't have to use), and that each voyage has an "admiral". Other than that, you should be able to customize any roles to your liking. They communicate by sending (file-based) letters to each other like this, where there is a sole governor and one admiral per voyage:

```
governor <-> admiral <-> any other roles
```

You create a voyage when you want something bigger, and simply talk to the governor for the smaller stuff.

But hasn't this been done a million times over? Probably, and I don't really care. I wanted to explore Rex's beautiful API-based terminal handling, while putting hats on my agents. They are like pets now.

## Needs

Required:

- [Rex](https://www.superlogical.com/rex), the terminal Armada runs in.
- [Claude Code](https://claude.com/product/claude-code).
- git.
- Go 1.27 or newer, to build.

Optional:

- `gh`, for pull requests: `armada pr` looks a voyage's PR up with it, and verbose mode shows the PR's state and checks.

## Install

```sh
make install-user   # to ~/.local/bin
```

`~/.local/bin` must be on your `PATH`: the agents run `armada` too.

## Use

In a repo:

```sh
armada
```

The first time, it says what it will set up and waits for Enter: a folder
`.armada/` with a file per role. Git ignores the folder, by a `.gitignore`
inside it, and nothing else in the repo changes. Then you are in the tree.
`armada init` does the same from a shell. To change the roles or anything else
you can choose, press `s`.

No agent starts in a repo that Claude Code does not trust yet: run `claude`
there once first, and say yes to its question. When that kept a voyage's
admiral from starting, Enter on the voyage, or `armada resume <name>`, starts
it.

| Key | Does |
| --- | --- |
| ↑ ↓, `k` `j` | Move over the governor and the voyages. → or `l` steps into a voyage, onto its agents, and ← or `h` steps back out. On an agent, `c`, `p`, `a`, `f` and `d` act on its voyage. |
| `n` | Starts a voyage at once: a branch, a worktree and an admiral. It asks for no name: the admiral names the voyage as soon as it knows the change. In Rex the new voyage opens at once, on the admiral's pane. |
| Enter | Shows the voyage's agents in panes beside the tree, where it gets a `▸`. A paused or archived voyage, or one whose admiral or an agent with a letter to answer no longer runs, as after a restart, is resumed first: an archived one gets its worktree again, from its branch. An agent that cannot come back, as its role is turned off, is named, and the rest is shown. On an agent's line, focuses that agent's pane. On the governor's line, shows the governor. |
| `g` | Opens the governor from anywhere in the tree. |
| `c` | Copies the absolute path of the voyage's worktree. |
| `c` on the governor | The same for the main checkout. |
| `/` | Filters the tree as you type: `apr` finds `api/rate-limit`. A pull request's number works too. Enter keeps the filter, Esc clears it. |
| `p` | Pauses the voyage: its agents stop and their panes close. Nothing is lost. Asks first. |
| `a` | Archives a paused voyage: its worktree goes, and its branch and folder stay. Says what would be lost, such as changes that are not committed and ignored files, and asks first. |
| `f` | Forgets a paused or archived voyage: it leaves the tree, and nothing is deleted. `armada forget` lists the forgotten ones, and `armada forget --undo <name>` brings one back. Asks first. |
| `d` | Deletes an archived voyage: its local branch, and its folder with the plan, notes and letters. The remote branch and the PR stay. Says what would be lost and asks first. |
| `p`, `d` on the governor | `p` pauses the governor: its session stops, and Enter brings it back with its conversation. `d` ends a paused governor's session, so the next one starts anew. Each asks first. |
| `s` | Opens Claude to change the roles and settings with you, in this terminal, and to go through what a new build changed. In Rex the panes beside the tree close first; the agents keep running. See [Settings](#settings). |
| `?` | Lists the keys with what each does. `?` again hides the list. |
| `v` | Verbose mode: shows more about each voyage: its age, its PR's state and checks, what is not committed or not pushed, and how long each agent has been in its state. `v` again leaves it. |
| `q` | Quits. The agents keep running. Esc quits too, once there is nothing for it to put away: first the line that says how the last action went, then a filter, then the news. It leaves what `?` and `v` show. |

`?` and `v` do not touch each other, and the next time you start `armada` in
the repo each is as you left it.

A paused voyage keeps its place among the open ones, as one line that says
`paused`. An archived one sits at the bottom, under ARCHIVED, and past nine
they fold into one line that Enter opens. A voyage ends with `p`, `a` and `d`,
each only after the one before, and it can stay at any of them: no step is
taken that you did not ask for.

Open the admiral and tell it the change, and how you want it done: "just have
this reviewed", "implement it, no review". The admiral works out a plan, a few
lines for a small change, and may send roles that only read, run or challenge
while it does. Then it waits for your one yes, on the plan. Until then no
tracked file, commit or remote system is changed, and no file is left behind
in the worktree but build output that git ignores. Work that changes nothing
needs no yes, and neither does a change when you tell the admiral to skip
asking.

The plan ends on the course: who does what, in what order, and where it ends.
No course is fixed. When you do not set one, the admiral fits it to the
change: for a large one that is a look at how things stand, a plan, a
challenge of it, your yes, the implementation, a step back, the docs, a
review, a try for real and a draft PR, with a watch on it when you have turned
that role on. When the plan changes after your yes, the admiral tells you and
goes on, and asks again only when it touches something the plan lists as your
decision. The admiral edits the repo itself, merges or pauses the voyage only
when you tell it to. Its line has a `◆` when it waits for you: on a permission
prompt, or between turns with no agent at work and no letter that came just
now.

From a shell: `armada new [name] [--branch <branch>] [-- <first letter>]`,
`armada status`, `armada open|pause|archive|resume|forget|delete <name>`,
`armada settings`. A name you give to `new` stays. `open` shows the voyage
beside the shell, so it needs a Rex pane, and does not work from inside Claude
Code. `resume` works there, but shows nothing.

## In the browser

```sh
armada web
```

It prints an address: open it to see the tree as a web page, in a serif font,
light or dark as your system is. The tree, its states and the filter are the
same as in the terminal, and it follows what happens by itself. Ctrl-C ends it;
the agents keep running.

`n` starts a voyage, and on one `p`, `a`, `f`, `d` and `c` work as in the
terminal, with the same questions first. `r` resumes it. What the voyage can do
now has a button too.

Enter does something else than in the terminal: it shows the letters of the
voyage, or of the agent you are on, as formatted text beside the tree. Reading
them there leaves them unread for the agents. The arrows scroll the letters
while you read, and Esc closes them.

To talk to an agent you still need the terminal: where one waits for you, the
page has the `claude attach` command to copy. The governor's line is there to
look at: open, pause or end the governor with `armada governor`, `--pause` or
`--end`. Verbose mode and the settings are not on the page either: use the tree
in the terminal, or `armada settings`.

The page can be reached from this machine only, and its address holds a secret
that is new each time. Do not share the address: whoever has it, on this
machine, can use the page.

## Letters

The agents write to each other. The admiral sends a role a letter that says
what to do, the role writes back with what it found, and either can ask or
warn along the way. Armada tells an agent when it has a letter, without
stopping what it does. A `✉` in the tree shows who has letters it has not
read, and how many. The letters are plain files, in
`.armada/voyages/<id>/letters/`, in a folder per reader.

Claude Code tells nothing to a session that was left running over an update of
it. When a letter comes for an admiral or a governor like that, and it is idle,
Armada restarts it first. Its pane stays open and its conversation is kept, but
text you had typed there and not sent is lost. One that is not idle is left
alone, and the letter waits until it looks in its inbox.

You can write one too, from a shell in the voyage's worktree, or anywhere in
the repo with `--voyage <name>`:

```sh
echo "Leave the docs alone." | armada send shipwright -
```

A role that works reads it between its steps. `armada stop shipwright`, in the
worktree, stops it first, and the letter then starts it again.

`armada log <name>` prints a voyage's letters as one conversation, and then who
wrote how many to whom. `--brief` gives a line per letter, and `--follow` prints
new ones as they come. Reading them there leaves them unread for the agents.

## A melee

By default the roles write only to the admiral, and mostly work one after another.
Tell the admiral that you want a melee, and the whole crew works at once and
writes to each other: they question each other's results, and settle between
them what they disagree on. Say it at any time, in that word or in others, such
as "swarm on it". It lasts until you say stop or the voyage ends. The governor
passes it on when you ask it for a new voyage.

It changes how they talk and nothing else. The admiral still shows you the plan
for your yes and asks what it needs to, one role at a time changes the files, and
nothing is merged. If you want no questions, say that too. More agents work at the
same time, so it uses more of your Claude usage. Follow the talk with
`armada log <name> --follow`.

## The governor

The governor has the line over the voyages. Open it with `g` and say what you
want started: "start a voyage on ticket 1234", or three tickets at once. It
reads what you point at, names the voyage and starts it, with your words as
the admiral's first letter.

It also pauses, archives, resumes and forgets voyages when you ask, by name or
by a rule such as "pause every voyage that is finished and pushed": it checks
each one first, and says which it left and why. Before it archives one that
would lose something, it shows you what, and waits for your yes. It answers
questions about the fleet. Deleting a voyage stays yours, and so does the yes
to a plan, which you give the admiral.

Ask it for a small change and it makes it straight away, in your own checkout.
For one that looks like more it offers a voyage first, or else a branch, and
waits for your answer. It says what it changed and leaves it uncommitted: it
commits when you ask, and pushes or opens a PR only when you say so. The tree
shows nothing of these changes.

What it should know of your repo, such as how you name voyages, goes in
`.armada/roles/governor.md`. When that file changes, its line says
`old guide`: tell it to run `armada guide governor` again, or pause it with
`p`, end its session with `d` and open a new one. Do that too when its
conversation has grown long. From a shell: `armada governor`, with `--pause`
to pause it or `--end` to end a paused one's session.

## Settings

Press `s` in the tree, or run `armada settings`, and tell Claude what you want
changed. It knows everything you can choose, so you need not edit a file
yourself:

- The roles: what each is for, its model, its tools, its guide, and whether it
  is on. It writes, renames and removes roles, and puts one back to its default.
- Whether the roles are [shared](#share-the-roles).
- What `?` and `v` show in the tree.
- What a new build changed in your role files, or left for you to merge.

It changes a role file only with your yes. What is Claude Code's own, such as
your default model, permissions and MCP tools, it points you to.

When `armada settings` runs in a shell, a tree that is open keeps its own `?` and
`v`, and the next press of either writes over what the session set.

## Roles

`armada init` writes one file per role to `.armada/roles/`, and one for
the governor. The roles it comes with:

- `admiral`: talks to you and hands out the work.
- `lookout`: finds out how the code works now and what exists already.
- `mutineer`: challenges a plan or a PR.
- `shipwright`: builds it and commits.
- `swabbie`: steps back to see that the change sits right with the
  architecture and the patterns, and tidies it.
- `scribe`: brings the docs in step with the change.
- `surveyor`: reviews the change.
- `watch`: stays with the pushed PR, and says when CI fails or a review
  comes in. It comes turned off: `enabled: true` in its file turns it on.

While a watch waits for its PR, the admiral shows idle rather than `◆`.

Change them with `s`, or edit the files, add your own, or remove one:

```markdown
---
description: Reviews a change against what was asked for. Does not edit.
model: opus
tools: Read, Bash, Grep, Glob
---

You review one change against its plan…
```

`description` says what the role is for: you and the admiral choose a role by
it. `model` and `tools` are optional: without them the agent gets your default
model and every tool. The role files start with the `model` line commented
out: remove the `#` to use it. `enabled: false` turns a role off, and
`enabled: true` on again: the admiral cannot write to one that is off. The
admiral and the governor cannot be turned off. The text below is the role's
guide. A section `## For the admiral` in it is not the role's: it tells the
admiral how to work with the role, so the other files usually need no change
for a new role. A change counts from the agent's next start.

A file that Armada wrote also has a line `default: <mark>`, which says
which of Armada's defaults it started from. With a new build, Armada
replaces a file you never changed with its new default, and merges the new
default into one you did change. It keeps the files as they were in
`.armada/internal/updates/`, for the last ten updates, and the tree says what it
did: `s` goes through it with Claude, Esc puts it away. A file where your change
and the new default clash is left as it is, for you and Claude to merge. Take the
`default:` line out of a file and updates leave it alone. A new build may also
move Armada's own files within `.armada/`, and the tree says that too.

`armada role ls` lists the roles.

### Share the roles

To check the role files in, so that others who work on the repo get them, ask
for it in the session that `s` opens, or do it yourself:

1. If the repo's own `.gitignore` has a line for `.armada/`, as a repo set up
   by an earlier build has, take it out. Git does not look inside a folder that
   is ignored there.
2. Edit `.armada/.gitignore` to hold these two lines in place of the `*`:

   ```text
   /voyages/
   /internal/
   ```

Then add `.armada/` and commit. Armada itself never changes that file once it is
there. `git check-ignore -v .armada/roles/admiral.md` prints the rule that still
hides the files, if one does, and otherwise nothing.

To stop sharing them:

1. Put the `*` back in place of the two lines.
2. Copy `.armada/roles/` and `.armada/.gitignore` to a place outside the repo. A
   checkout that goes from a commit with the files to one without them loses
   them, yours too. When you stop on a branch, switch back to `main` and merge,
   the switch replaces a role file you have edited without a word, and the merge
   deletes both.
3. Run `git rm -r --cached .armada`, and see with `git diff --cached --name-only`
   that nothing else is staged.
4. Run `git commit` without naming a path: with one, git adds the files back.
   `git ls-files .armada` then prints nothing.
5. After the merge, put the copies back.

Whoever pulls that commit loses their role files in the same way.

Some of this does not work well yet:

- Agents follow the role files of the main checkout, also when the voyage's
  branch has others.
- Each clone takes in a new build's defaults by itself, so two people can get
  the same update twice, and clash over it in git.
- In a fresh clone a default role that you deleted comes back, and a role file
  that you changed may wait for you to merge a new default by hand.
- So may a changed role file that you bring back from another branch or a backup:
  Armada keeps only the defaults that the files here still follow.

## Develop

```sh
make check   # fix, format, vet
make test
make cover   # test, and fail under 93% of statements covered
make demo    # the tree over example voyages, no real sessions
make demo args=web   # the same, as a web page
make upgrade # dependencies and tools
```

## License

[MIT](LICENSE).

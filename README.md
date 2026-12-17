<p align="center">
  <img src="assets/img/logo.smaller.png" alt="Armada" width="440">
</p>

<p align="center">Tiny Rex-native TUI for Claude orchestration.</p>

<p align="center">
  <img src="assets/demo/full-view.png" alt="Armada in Rex: the tree of voyages on the left, and beside it the open voyage's admiral, implementor and reviewer, each in a pane">
</p>

Armada lets you embark on multiple voyages in parallel, maintains a set of agents with different roles, each displayed in a separate Rex pane. You talk to the admiral, the admiral keeps the voyage's agents aligned. Beside the voyages sits a governor, who starts, closes, resumes and forgets voyages, makes small changes and answers questions.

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

- `gh`, for pull requests. Without it the tree shows no PR, and closing a
  voyage keeps its worktree.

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
`.armada/` with a file per role, and a line for it in `.gitignore`. Then
you are in the tree. `armada init` does the same from a shell, and
`armada init --no-ignore` leaves `.gitignore` to you.

No agent starts in a repo that Claude Code does not trust yet: run `claude`
there once first, and say yes to its question. When that kept a voyage's
admiral from starting, `r` on the voyage, or `armada resume <name>`, starts it.

| Key | Does |
| --- | --- |
| `n` | Starts a voyage at once: a branch, a worktree and an admiral. It asks for no name: the admiral names the voyage as soon as it knows the change. In Rex the new voyage opens at once, on the admiral's pane. |
| Enter | Shows the voyage's agents in panes beside the tree, where a `▸` marks it. On the governor's line, shows the governor. |
| `g` | Opens the governor from anywhere in the tree. |
| `/` | Filters the tree as you type: `apr` finds `api/rate-limit`. A pull request's number works too. Enter keeps the filter, Esc clears it. |
| `c` | Closes the voyage. Its agents stop. On the governor's line it ends the governor's session, so the next one starts anew. |
| `r` | Resumes a voyage after a restart, or opens a closed one again while its worktree is there. |
| `f` | Forgets a closed voyage: it leaves the tree, and its folder and branch stay. `armada forget` lists the forgotten ones, and `armada forget --undo <name>` brings one back. |
| `d` | Deletes a closed voyage: folder, worktree and local branch. Asks first. |
| `?` | Lists the keys with what each does, and folds the list again. |
| `q` | Quits. The agents keep running. Esc quits too, once there is no list, filter or news for it to put away. |

Closed voyages sit at the bottom, under CLOSED, the one that changed last first.
Past nine they fold into one line, and Enter on it shows them. So a
voyage ends with `c`, and then `f` takes it off the tree, `d` deletes it,
or it stays.

Open the admiral and tell it the change, and how you want it done: "just
have this reviewed", "implement it, no review". No course is fixed. When
you do not say, the admiral proposes one that fits the change and waits for
your yes: for a large change that is a plan, a challenge of it, your go,
the implementation, a draft PR and a review. The admiral edits the repo
itself, merges or closes the voyage only when you tell it to.

From a shell: `armada new [name] [--branch <branch>] [-- <first letter>]`,
`armada status`, `armada open|close|resume|forget|rm <name>`. A name you give
there stays, unless you agree to another the admiral proposes.

## Letters

The agents write to each other. The admiral sends a role a letter that says
what to do, the role writes back with what it found, and either can ask or
warn along the way. Armada tells an agent when it has a letter, without
stopping what it does. A `✉` in the tree shows who has letters it has not
read, and how many. The letters are plain files, in
`.armada/voyages/<id>/letters/`, in a folder per reader.

You can write one too, from a shell in the voyage's worktree, or anywhere in
the repo with `--voyage <name>`:

```sh
echo "Leave the docs alone." | armada send implementor -
```

A role that works reads it between its steps. `armada stop implementor`, in the
worktree, stops it first, and the letter then starts it again.

## The governor

The governor has the line over the voyages. Open it and say what you want
started: "start a voyage on ticket 1234", or three tickets at once. It
reads what you point at, with whatever your Claude Code can read it with,
names the voyage and starts it, with your words as the admiral's first
letter. You stay with the governor. The voyage shows in the tree, and
its admiral's line has a `!` when it waits for you: between turns, with no
agent at work and no letter that came just now.

It also closes, resumes and forgets voyages when you ask: "close every voyage
that is finished and pushed", "forget the closed ones whose PR is merged", or
"bring them all back" after a restart. It checks each voyage first, and says
which it closed and which it left, and why. Deleting a voyage stays yours,
with `d`.

It also makes small changes that need no voyage, in your own checkout. "Fix
that typo on a branch and commit it" is enough, as in any Claude session. It
commits on your main branch only when you say so, and pushes or opens a PR
only when you ask. When the branch you are on has nothing to do with the
change, it says so first. Such a change keeps it busy and fills its
conversation, so end its session with `c` now and then.

And it answers questions about the fleet: which voyages wait for you, what
a reviewer said.

It can write to a voyage's admiral, and an admiral to it, but it commands no
voyage. Your go on a plan still goes to the admiral, in the admiral's pane.
Armada knows no ticket system: what the governor should know of your repo,
such as how you name voyages, goes in `.armada/roles/governor.md`.

The governor stays for as long as you let it, and follows the guide it
read when it started. When you change `governor.md`, or a new build does,
its line says `old guide`. Tell it to run `armada guide governor` again,
or end its session with `c` and open a new one.

From a shell: `armada governor`, and `armada governor --end` to end its
session.

## Roles

`armada init` writes one file per role to `.armada/roles/`, and one for
the governor. Edit them, add your own, or remove one:

```markdown
---
description: Reviews a change against what was asked for. Does not edit.
model: opus
tools: Read, Bash, Grep, Glob
---

You review one change against its plan…
```

`description` says what the role is for: you and the admiral choose a role
by it. `model` and `tools` are optional: without them the agent gets your
default model and every tool. The role files start with the `model` line
commented out: remove the `#` to use it.
The text below is the role's guide. Armada adds to it how the agent reads and
writes letters. A change counts from the agent's next start.

A file that Armada wrote also has a line `default: <mark>`, which says
which of Armada's defaults it started from. With a new build, Armada
replaces a file you never changed with its new default, and merges the new
default into one you did change. It keeps the files as they were in
`.armada/updates/`, and the tree says what it did: `u` goes through it
with Claude, Esc puts it away. A file where your change and the new
default clash is left as it is, for you and Claude to merge. Take the
`default:` line out of a file and updates leave it alone.

`armada role ls` lists the roles. `armada role edit` opens Claude to change
the roles with you, or to write, rename or remove one, and to work the
change into the admiral's guide and the other guides.

## Develop

```sh
make check   # fix, format, vet
make test
make cover   # test, and fail under 93% of statements covered
make demo    # the tree over example voyages, no real sessions
make upgrade # dependencies and tools
```

## License

[MIT](LICENSE).

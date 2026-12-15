<p align="center">
  <img src="assets/img/logo.smaller.png" alt="Armada" width="440">
</p>

<p align="center">Tiny Rex-native TUI for Claude orchestration.</p>

Armada lets you embark on multiple voyages in parallel, maintains a set of agents with different roles, each displayed in a separate Rex pane. You talk to the admiral, the admiral keeps the fleet aligned.

## Needs

Required:

- [Rex](https://www.superlogical.com/rex), the terminal Armada runs in.
- [Claude Code](https://claude.com/product/claude-code).
- git.
- Go, to build.

Optional:

- `gh`, for pull requests. Without it the tree shows no PR, and closing a
  voyage keeps its worktree.

## Install

```sh
make install-user   # to ~/.local/bin
```

## Use

In a repo, once:

```sh
armada init
```

It adds `.armada/` to `.gitignore`. `armada init --no-ignore` leaves that
to you.

Then:

```sh
armada
```

| Key | Does |
| --- | --- |
| `n` | Starts a voyage at once: a branch, a worktree and an admiral. It asks for no name: the admiral names the voyage as soon as it knows the change. In Rex the new voyage opens at once, on the admiral's pane. |
| Enter | Shows the voyage's agents in panes beside the tree. |
| `/` | Filters the tree as you type: `apr` finds `api/rate-limit`. A pull request's number or a stage works too. Enter keeps the filter, Esc clears it. |
| `c` | Closes the voyage. Its agents stop. |
| `r` | Resumes a voyage after a restart. |
| `d` | Removes a closed voyage: folder, worktree and local branch. Asks first. |
| `q` | Quits. The agents keep running. |

Open the admiral and tell it the change, and how you want it done: "just
have this reviewed", "implement it, no review". No course is fixed. When
you do not say, the admiral proposes one that fits the change and waits for
your yes: for a whole change that is a plan, a challenge of it, your go,
the implementation, a draft PR and a review. The admiral edits the repo
itself only when you tell it to. Merging stays with you, and so does
closing the voyage: the admiral never does.

From a shell: `armada new [name] [--branch <branch>] [-- <first message>]`,
`armada status`, `armada open|close|resume|rm <name>`. A name you give
there stays, unless you agree to another the admiral proposes.

## Roles

`armada init` writes one file per role to `.armada/roles/`. Edit them, add
your own, or remove one:

```markdown
---
description: Reviews a change against what was asked for. Does not edit.
model: opus
tools: Read, Bash, Grep, Glob
stage: review
---

You review one change against its plan…
```

`description` says what the role is for: you and the admiral choose a role
by it. `model` and `tools` are optional: without them the agent gets your
default model and every tool. `stage` is the word the tree shows on a
voyage while the role has its newest task.
The role files start with the `model` line commented out: remove the `#` to
use it.
The text below is the role's guide. A change counts from the agent's next
start.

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

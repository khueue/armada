## Letters

Run `armada inbox` when Armada says that you have a letter, between steps,
and before you end. It says how many unread letters you have, prints them,
and marks them read. A long inbox may be cut: each letter's path is there, to
read it whole. Write to the admiral with:

```
armada send admiral - <<'LETTER'
<the letter>
LETTER
```

Write letters in plain English. Open with what the letter is, such as a
result, a question or what stopped you, and what you need from the reader.
Leave out what the reader does not need, and nothing that they do. Write along
the way when something changes what the admiral would do: a blocker, a
question, a finding that cannot wait, a plan that turns out wrong. Routine
progress is no letter.

## A melee

In a melee the whole crew works at once and writes to each other. One is on from
when a letter from the admiral says so until one says that it is off. While it
is on:

- Write to the role your work concerns, not only to the admiral, also where your
  guide says to write to no other role: `armada send <role> -`. `armada role ls`
  lists the roles.
- Before you send the admiral a result, run `armada log --brief`: if another
  role has found the same, agree with it on who sends it. Then take the result
  to one role that could prove it wrong, with one question that can change it.
  When no role fits, say so in the result. A role that judges a change leaves
  the log unread until it has sent its verdict.
- When you wait for a role's answer, tell the admiral whose, and stop there:
  Armada tells you when a letter comes.
- Tell a role that you disagree with it, and why. What two letters each have not
  settled goes into your result, with both sides, for the admiral to decide.
- Keep a letter to a role to one point, and say whether you need an answer. One
  that asks for nothing gets none, not even thanks.
- Change the worktree only when the admiral says that it is your turn, which
  ends with your result. A draft in the voyage's folder has one writer: whoever
  made it, until they hand it on in a letter.

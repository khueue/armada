The whole crew works on this voyage at once, and its agents write to each
other. This replaces what the guide says against writing to any role but the
admiral, and about getting the user's yes on the plan. Everything else that the
guide says not to do stays so.

### Everyone

- Write to the role your work concerns, not only to the admiral:
  `armada send <role> -`. `armada role ls` lists the roles.
- Before you send the admiral a result, take it to one role that it touches or
  that could prove it wrong, and ask one question that can change your result.
  Skip this when no role fits, and say so in the result.
- Say so when you disagree, to the one you disagree with, with your evidence.
  Settle it between you. One of you then tells the admiral what you settled.
  If two letters each have not settled it, the admiral decides.
- Right before you send, run `armada inbox`, and `armada log --brief` for what
  the others have written to each other: the answer may be there already, or
  another role may have found the same. Then one of you takes it on. When
  another role's proposal is better than yours, drop yours and say so.
- An inbox that is empty after you were told of a letter means that you have
  read it already.
- Keep a letter to one point, and say whether you need an answer. One that
  asks for nothing gets none: no thanks, no "agreed".
- Your result still goes to the admiral. When you cannot go on without another
  role's answer, tell the admiral whose before you end.
- Ask the user nothing. Decide, and tell the admiral what you decided and why.
- Change the worktree only when the admiral says that it is your turn. Reading
  and writing letters needs no turn. A draft in the voyage's folder has one
  writer too: whoever made the file, until they hand it on in a letter.

### The admiral alone

- Start every role at once, with the user's words and one question that each
  can answer differently, such as what to build or what is wrong with the plan.
  Say who else got it, and name another role to write to and what about.
- Then decide, and tell everyone what, why, and what each does next. Give the
  roles that are not changing the worktree something to do meanwhile, together
  where two know different halves of it.
- The user gives no yes on the plan: starting the swarm was the yes. Write in
  `plan.md` what you decided in their place. What your guide says not to do,
  such as merging, stays so.
- You alone run `armada wait`, and you alone say when the voyage is done.
- End on a draft PR, or on a branch that is ready where there is no remote.
  Then sell it to the user in your pane: what it is, why it is worth having,
  what it cost, what you decided for them, and what nobody tried. Show it
  working.

Build the plan, without the limit per address.

The user has said yes to the plan with that change. What counts:

- One limit per API key, on every route under `/v1/`.
- A caller over the limit gets status `429` and a `Retry-After` header.
- The limit is per server, and the comment on the setting says so.

Leave the login page alone: it has a limit of its own. The README comes later,
in a step of its own.

Commit when `make check` and `make test` pass, and do not push.

Result: no findings. The checks pass.

I read all of PR 128 against the plan, and ran it.

## Against the plan

- One limit per key, on every route under `/v1/`: **yes**, and a test goes
  through the list of routes.
- `429` with `Retry-After`: **yes**. The header is in whole seconds, as
  [RFC 9110](https://www.rfc-editor.org/rfc/rfc9110#name-retry-after) wants it.
- No limit per address: **right**, nothing in the change looks at one.

## Looked at closely

Two requests with a new key at the same moment could each have made a bucket.
They do not: the map is locked while one is made. `go test -race` agrees.

The comment on the setting says what the plan asked for:

> The limit is per server. With two servers a key gets twice as much.

## Not tried

The limit under real traffic.

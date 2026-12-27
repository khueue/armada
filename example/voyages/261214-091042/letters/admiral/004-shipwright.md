Result: built, in two commits. The checks pass.

## How it works

Each key has a bucket of tokens that fills up at a steady pace. A request takes
one, and is refused when there is none:

```go
func (l *Limits) Allow(key string) (ok bool, wait time.Duration) {
	r := l.bucket(key).Reserve()
	if wait = r.Delay(); wait > 0 {
		r.Cancel() // a refused request costs nothing
		return false, wait
	}
	return true, 0
}
```

`wait` becomes the `Retry-After` header, rounded up to whole seconds.

## The settings

| Setting | Default | What it does |
| --- | --- | --- |
| `RATE_LIMIT` | 600 | Requests a minute for each key |
| `RATE_BURST` | 100 | Requests a key may send at once |
| `RATE_IDLE` | 10m | How long an unused key is remembered |

## Tried

- `make check` and `make test` pass.
- With `RATE_LIMIT=60` and `RATE_BURST=5`, six requests in a row gave five
  times `200` and then `429`, with `Retry-After: 1`.

## Not tried

- Two servers behind one address. Each counts by itself, as the plan says.

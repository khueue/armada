Result: go. A limit per key is enough; leave out the one per address.

## Why one limit is enough

The plan has two limits, one per API key and one per address. Every route that
costs anything needs a key already, so the second limit guards only the login
page, which has a limit of its own.

It would also do harm. A whole office often shares one address, and **one busy
script there would lock out everybody else**.

## What I tried to break

1. *Many keys for one customer.* A customer can have at most five, so the most
   they get is five times the limit. That is fine for now.
2. *A restart.* The counts are in memory, so a restart clears them. A caller
   gains at most one burst.
3. *Two servers.* Each one counts by itself, so the real limit is twice what is
   set. The plan does not say so, and it should.

## What to change in the plan

- Leave out the limit per address.
- Say that the limit is per server.

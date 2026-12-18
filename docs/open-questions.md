# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

## How does `watch` get the server's token?

Slice 5 of M7 makes `watch` connect to `serve` when it is running. D139 and
D148 make the printed address the way to the token, and it exists only in
`serve`'s output. `watch` needs another way to learn it, or to read events
without it. The owner-only per-document socket (D133) is the likely channel.

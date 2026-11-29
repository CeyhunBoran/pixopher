# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

## Rendering

- **WebP encoder**: a pure Go library is the plan. Which one is pure Go,
  MIT/BSD/Apache-licensed and maintained? And if none passes those checks
  by M9, do we write a small lossless encoder or postpone WebP?

## Art features

- **Sweetie 16 in `default`**: GrafxKid is being asked for permission
  (D76). If there is no answer before the 0.1 release in M3, does
  `default` switch to an original palette, or to one with a clear license?


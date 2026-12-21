# Backend Specs

> Only what the source cannot answer: why it is done this way, what is forbidden,
> and what breaks when a rule is crossed. Signatures, fields, env keys, error
> codes and counts are read from the code — copying them here only creates
> something that rots.

---

## Block shape

One constraint per heading; the heading ends in an anchor (`{#slug}`) so
`req:<file>#<slug>` can point at it. Two parts only:

- **Trigger** — when the block applies.
- **Constraint** — what must hold, and what breaks when someone crosses it.

## Example: atomic write {#atomic-write}

**Trigger** any path that writes a spec file or a build artifact.

**Constraint**
- Write a sibling temp file and rename it into place; never overwrite in place.
  A failure halfway leaves half a file, and the reader cannot tell it from an old
  one — there is no error to observe afterwards.

## Example: no leftovers on failure {#no-leftovers}

**Trigger** any failure path of a writer.

**Constraint**
- Remove the temp file when the write fails. A leftover reads as corruption, and
  req:backend/index#atomic-write is why the temp file exists at all.

## Sample assertion

A number a machine can re-check goes in an assert fence next to the prose, so
drift fails `specs --check` instead of reading like a fact:

```assert
has-count .specrune/spec/backend/index.md {#no-leftovers} 2
```

It counts non-overlapping occurrences of the literal in the target file. This
literal appears twice here — the heading above, and this line — which is why the
expected count is 2. Replace the path, the literal and the count with a fact this
project depends on, or delete the fence while there is no such fact.

## Files in this layer

One file until it stops fitting. Split after 16 KB, or when a second unrelated
subject shows up — and delete first: most of the time what goes is worth more
than what comes. Adding a file means adding a row here, and the row must
**link** the file, not merely name it in backticks: the gate reads markdown
links, so a backticked cell is not a row. Once this table has any row, a sibling
file that no row links is reported as an `index-orphan`.

| File | Covers | Status |
|------|--------|--------|
| [桌面会话](desktop-sessions.md) | 活跃项目预览、派发回执、共享会话归属与托管交接 | Active |

---

## How to Fill This File

1. Write what this project **actually does**, not what it should do. Quote real
   code as the example.
2. Delete any section this project has no answer for, and delete the example
   block once you have replaced it. If an assertion below counts an anchor of a
   block you removed, delete that assertion with it: a leftover count fails
   `specs --check` forever. An empty heading with "To be filled" under it is worse
   than a missing one — it teaches every reader that the file is not maintained.
3. Point at the file that owns a fact and state the rule; never copy a signature,
   a field list, an error table or a count. Those are source facts with no gate
   behind them: they read fine long after they stopped being true.
4. State a number a machine can re-check (a limit, a default) in an assertion
   fence next to the prose, so drift fails `specrune specs --check` instead of
   reading like a fact.
5. Keep history out of the body: the file's **last** section may be `## 附录` (or `## Appendix`);
   it is cut out on injection and left as a one-line pointer, so background and
   provenance stay in the file without costing every reader. Put the heading
   anywhere else and nothing is cut — the whole file is injected with a warning.

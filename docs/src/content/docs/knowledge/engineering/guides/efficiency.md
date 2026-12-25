---
type: Guide
title: How to avoid repeated work
description: Python and Go code that breaks the efficiency rules, how to fix it, and what the lint rules for it read.
x-afakt-id: 01mamhr4zvf269jwhe3yxze5b1
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T17:31:59Z"
---

# How to avoid repeated work

The [efficiency rules](../../../../../rules/engineering/efficiency.yaml) keep a run from doing the same work twice. This page shows code that breaks them, and what to write instead.

## Code that breaks the rules

This Python code breaks `efficiency-001`, `efficiency-003`, and `efficiency-005`:

```python
for number in numbers:
    subprocess.run(["gh", "pr", "view", number], check=True)  # 001
    time.sleep(1)  # 003
lines = handle.readlines()  # 005
total = sum(list(values))  # 005
```

This Go code breaks the first two:

```go
for _, number := range numbers {
	_ = exec.Command("gh", "pr", "view", number).Run() // 001
	time.Sleep(time.Second)                            // 003
}
```

To fix it:

- Make one `gh pr list` call before the loop, through the one function that starts `gh`, and pass its result on.
- Wait for an event instead of sleeping.
- Loop over `handle` and pass `values` to `sum` directly. In Go, read with a `bufio.Scanner` instead of reading the whole file.

## Lint rules for these mistakes

`rules/lint/ast_grep/rules/efficiency/` has ast-grep rules for these three: `efficiency-001-py`, `efficiency-001-go`, `efficiency-003-py`, `efficiency-003-go`, and `efficiency-005-py`. Their tests run them on examples only. `@afakt_rules//lint/ast_grep:efficiency_planted_test`, for one, expects each rule to find its planted mistake.

They don't read afakt's own Python or Go code yet. Until they do, look for these mistakes yourself in each change.

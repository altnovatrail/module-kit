# DEBT.md — technical debt of `module-kit`

Table 4 of [RUN.md](../RUN.md): what was put off on purpose, its risk, when to return.

- Never read whole: take the rows the task and its sections name — `grep -n '^| Д10 ' run/DEBT.md` — and those `grep -n` finds by the paths and parts it changes (RUN.md rule 2).
- A row is what a task leaves open (RUN.md rule 9) and holds only what is open: drop a closed part, delete the row once closed.

## Table 4. Technical debt

Numbers are not reused: next — Д27.

| ID | Debt | From | Risk while open | When to return |
|---|---|---|---|---|
| Д10 | Starlark memory in the process is unbounded (R11): a builtin takes hundreds of megabytes in a few steps, and neither steps nor the clock stop it | T03 | A mistake in an official module's task can bring `api`'s process down out of memory, and a solver a run of the CLI in CI of `modules` | At stage 4, when third parties write modules. `spec` answered В12 in О-9: a third-party module's Starlark then runs in a process of its own with a memory limit, and how is for tasks of `api` and `module-registry`. Until then the tasks and solvers of official modules go through the review of `modules` |
| Д26 | `moduleindex` never lets a withdrawn task change its reason (`markTasks` of `moduleindex/tasks.go`, `module-index.entries-kept`): a task released as `answer_leak` whose key is later found wrong cannot become `wrong_key`. Option: allow this one change, to `wrong_key`; it changes the text of the module index in spec's `format/`, so spec goes first | T1067 spec | A self-hosted copy never drops the evidence of that task, and in production `api tasks list` shows the stop for `wrong_key` as not in the index | The first such case, or the next change of the format |

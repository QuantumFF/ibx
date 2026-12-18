# Coding standards

Review rules that need judgement; anything a check can enforce lives in `scripts/check` instead.

## Docs

- A doc in `docs/` records what neither the code nor an ADR can show: facts from outside the repo (how SSH, rsync or an agent's hooks behave, measured numbers) and recipes that touch several files. Why a design is so, and rules that span files, go in an ADR. A doc points to the file that owns a concern rather than describing that file.
- A doc paragraph that restates code is a finding: signatures, argument or return shapes, flag, setting or enum lists, what a test checks, or which issue added what. The fix is to delete it, leaving at most a pointer to the file. A stale paragraph of that kind is fixed the same way, not by bringing it up to date.
- A change that adds a reason or a cross-file rule records it in an ADR; an outside fact goes in the doc that owns the area. Each once; others link to it.
- A code comment is a finding (`AGENTS.md`); a doc paragraph that excuses a shortcut is too, and is fixed the same way: fix the shortcut, or file an issue when the fix waits on something outside this repository.

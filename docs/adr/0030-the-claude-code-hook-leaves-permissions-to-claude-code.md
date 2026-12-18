# The Claude Code hook leaves permissions to Claude Code

`ibx hook claude-code` is Claude Code's `PreToolUse` hook for `Bash`. It turns the message into a Routing request ([ADR 0025](0025-routing-reads-the-command-as-shell.md)) and answers in Claude Code's format ([agent hooks](../agent-hooks.md#claude-code)). `ibx hook install claude-code` and `ibx hook remove claude-code` edit the person's user settings. Each agent's adapter has its own package under `internal/hooks`; what they share is limited to editing a JSON settings file in place, in `internal/hooks/jsonfile`.

## The reply

- **Send:** `updatedInput` is the whole `tool_input` with only `command` replaced, because Claude Code takes `updatedInput` as the complete new input. Every other field passes through as the agent sent it, so `timeout`, `run_in_background` and `dangerouslyDisableSandbox` keep their meaning, and a command that outlasts its timeout moves to the background with `ibx run` still attached. `additionalContext` tells the agent where the command ran, from `routing.Route`, so every agent's adapter can pass on the same text.
- **Keep local:** no output, so the command runs unchanged under Claude Code's own rules and sandbox.
- **Keep local with advice:** `additionalContext` only.
- **Refuse:** `permissionDecision: "deny"` with the explanation as `permissionDecisionReason`, which Claude Code shows to the agent. A JSON denial says the same as exit code 2 without making ibx's failures and its refusals look alike.

The hook never answers `permissionDecision: "allow"`. Claude Code checks its permission rules against the rewritten `ibx run …`, so an `allow` from ibx would run commands that the person's rules would have stopped, `rm -rf` hidden in a pipeline with a heavy command among them. Left to Claude Code, the person decides once, with a rule such as `Bash(ibx run *)`, whether commands sent through ibx need asking.

## What the installer changes and what it only tells

The installer adds one group, `{"matcher": "Bash", "hooks": [<ibx>]}`, at the end of `hooks.PreToolUse` in `$CLAUDE_CONFIG_DIR/settings.json`, or `~/.claude/settings.json`. It finds its own handler by the command ending in `ibx' hook claude-code`, so installing again replaces it and removing takes out only that handler, and any list or object that it alone left empty. The hook's command holds the absolute path of the ibx that installed it. A timeout of 30 seconds keeps a stuck hook from holding the agent for Claude Code's default of 10 minutes; when it runs out, the command runs on the Sender unchanged.

Settings are rewritten in place: keys keep their order, values ibx doesn't touch keep their text apart from indentation, and HTML characters stay unescaped. The file is replaced atomically through its symlink target. A file that isn't a JSON object is left alone with an error.

The installer adds no permission rule and doesn't change the sandbox. Both decide what an agent may do unasked, so they are the person's approvals ([spec #3](https://github.com/QuantumFF/ibx/issues/3), story 75). It reads the settings and names each one still missing, with the exact text to add:

- an allow rule for `ibx run`, without which Claude Code asks before every sent command;
- `"ibx run *"` in `sandbox.excludedCommands` when the sandbox is on, since ssh can't leave Claude Code's sandbox; this also takes sent commands out of the sandbox, and the message says so;
- `disableAllHooks`, which turns the hook off.

A sent command calls `ibx` by name ([ADR 0025](0025-routing-reads-the-command-as-shell.md#the-rewritten-command)), so the installer also says when the `ibx` on `PATH` isn't the one installing the hook. On a computer that still has the Bash version, a development build's hook would otherwise hand its calls to that.

## Considered options

- **Answering `allow` for sent commands.** Rejected for the reason above.
- **Adding the allow rule and the sandbox exclusion during install.** Rejected because either one widens what agents may do without asking, which the person has to choose.
- **Setting `dangerouslyDisableSandbox` in `updatedInput`.** Not done until the release check in #48 shows whether Claude Code obeys it from a hook; it would also bring a permission prompt of its own.
- **Decoding settings into a map and writing it back.** Rejected because Go sorts map keys and escapes `<`, `>` and `&`, which rewrites a person's whole file.

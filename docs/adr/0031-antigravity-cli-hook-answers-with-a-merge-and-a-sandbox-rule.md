# Antigravity CLI's hook answers with a merge, and its sandbox rule needs a person's yes

Antigravity CLI's heavy commands reach ibx through a `PreToolUse` hook on `run_command` (stories 64, 65 and 75). `internal/hooks/antigravity` translates its message into a Routing request ([ADR 0025](0025-routing-reads-the-command-as-shell.md)) and the decision back into its reply, and installs and removes the hook. How Antigravity CLI treats hooks and its sandbox is in [`docs/agent-hooks.md`](../agent-hooks.md#antigravity-cli).

## The reply

Antigravity CLI merges `overwrite` into the tool's arguments one key deep, so the reply names only `CommandLine`, and the model's other arguments, such as `WaitMsBeforeAsync` and `BypassSandbox`, stay as they were. A sent command answers `"decision": "allow"` beside `overwrite`, because versions before 1.5.30 read an answer that held only `overwrite` as a denial; `allow` is also the default, so it changes nothing on later versions. A refused reason for keeping a command local answers `deny` with the explanation in `reason`. Keeping a command local with advice answers `allow` with the advice in `reason`, since `PreToolUse` has no field that adds context for the model, and the command runs unchanged either way. Anything else, including other tools and other events, gets an empty object.

Exit code 2 doesn't block in Antigravity CLI, and a hook that fails is ignored. So an ibx failure in the hook exits 125 as usual ([ADR 0010](0010-ibx-failures-exit-with-125.md)), and the original command runs on the Sender, which is the safe outcome.

## Installing

`ibx hook install antigravity` adds one entry named `ibx` to `~/.gemini/config/hooks.json`, the file every project loads, and leaves the other entries alone. The entry starts the `ibx` that installed it by its full path, so a development build's hook calls the development build. `ibx hook remove antigravity` deletes that entry. Both read the files as JSON objects and refuse to touch a file that isn't one.

## The sandbox

With the sandbox on, `ibx run` can't reach a Machine, so the install adds `command(ibx run --agent antigravity --sandboxed)` to `permissions.allow` in `~/.gemini/antigravity-cli/settings.json`, the rule that lets a command starting with those words run outside the sandbox without asking. The hook's call always starts that way, and a call without `--sandboxed`, which ibx might run on the Sender, stays in the sandbox. It adds the rule the way Codex's rule is added: only in an interactive terminal, after showing the rule and saying that commands sent through ibx leave the sandbox too. Without a yes nothing changes, not even the hook, because a hook that rewrites commands into calls that fail inside the sandbox would break Routing without a word.

The sandbox counts as on when `enableTerminalSandbox` is true or `agentMode` is `auto` or missing, since `auto` is the default from 1.5.7 and turns the sandbox on. A session started with `agy --sandbox` can't be seen from the settings, so the install says to run it again when the sandbox is turned on later.

## Handing commands back

The hook sets `Sandboxed` in its Routing request, so every call it makes carries `--sandboxed`, and `ibx run --sandboxed` hands a command it would run on the Sender, such as one outside any Checkout, back to the agent with exit code 125 instead of running it outside the sandbox. This is the one mechanism for every agent whose sandbox ibx leaves, described in [ADR 0032](0032-codex-runs-ibx-outside-its-sandbox-and-gets-sender-commands-back.md#commands-for-the-sender-are-handed-back), which also says why the hook sets it whether or not the sandbox is on. Removing the hook removes the rule when `settings.json` holds it.

## Considered options

- **`permissionOverrides` in each reply instead of a rule in the settings.** Rejected because it would let `ibx run` out of the sandbox without the person seeing the rule, and the spec asks for consent.
- **Setting `BypassSandbox` in `overwrite`.** Rejected for the same reason, and because the docs don't say that a hook's value is obeyed.
- **Installing the hook without the rule when the person says no.** Rejected, as above: every sent command would fail on `ssh`.
- **`command(ibx run)` with a record per agent in ibx's state folder that `ibx run --agent antigravity` checks.** This was the first version. Rejected for the reasons in [ADR 0032](0032-codex-runs-ibx-outside-its-sandbox-and-gets-sender-commands-back.md#considered-options): the wider rule let every `ibx run` out of the sandbox, including calls ibx would run on the Sender.

## Consequences

- The global `hooks.json` is shared with the Antigravity App and IDE, so the hook routes their commands too.
- Rewriting `settings.json` keeps every key but not their order or the file's spacing.
- The points the docs leave open, such as whether the permission check sees the rewritten command, whether a `command(...)` rule matches the leading words of a longer command, and whether `reason` reaches the model with `allow`, wait for the live check in #48.

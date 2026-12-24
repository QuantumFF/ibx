# Agent hooks and sandboxes

How Claude Code, Codex and Antigravity CLI let a hook rewrite a shell command, how long they wait for one, and what their sandboxes allow. Most of it comes from documentation and source read on 2026-12-18. Points marked **live test** were not run against an account. Claude Code and Codex were then checked live on the same day, as recorded in [Live check](#live-check). Antigravity CLI was not.

Versions read:

- Claude Code 2.1.352, the docs at https://code.claude.com/docs and https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md, and sandbox-runtime 0.0.83 at commit `18a8172` of https://github.com/anthropic-experimental/sandbox-runtime.
- Codex 0.179.0, tag `rust-v0.179.0` of https://github.com/openai/codex, commit `def35dcf1e9d26e96d542cbe87d9db15d088cb6b`. Links below that start with `codex-rs/` are relative to https://github.com/openai/codex/blob/def35dcf1e9d26e96d542cbe87d9db15d088cb6b/. The Codex docs at developers.openai.com/codex now redirect to https://learn.chatgpt.com/docs.
- Antigravity CLI 1.5.30, released 2026-12-12, and the docs at https://antigravity.google/docs. Its source isn't public, so only the docs were read.

## Rewriting a command

### Claude Code

Source: https://code.claude.com/docs/en/hooks#pretooluse-decision-control.

- The event is `PreToolUse` and the tool is `Bash`. The command is the string `tool_input.command`. `tool_input` also holds `description`, `timeout` and `run_in_background`, and can hold `dangerouslyDisableSandbox` and `allowed_domains` (https://code.claude.com/docs/en/sandbox-reference#new-hosts-and-unsandboxed-commands-by-permission-mode).
- Common input fields include `session_id`, `cwd`, `permission_mode`, `tool_use_id` and `transcript_path`.
- The hook answers with `hookSpecificOutput.updatedInput`. The docs say it "Replaces the entire input object, so include unchanged fields alongside modified ones." Since 2.1.300 unknown keys are dropped, and input the tool rejects denies the call.
- Permission rules and the choice to move a command to the background are judged against the rewritten input: "Claude Code evaluates permission rules and a Bash command's auto-background eligibility against the input your hook returns, not the input Claude sent." An allow rule therefore has to match `ibx …`, not the agent's command.
- `updatedInput` works without a `permissionDecision`, and the call then goes through the normal permission check. In auto mode a rewritten call can be denied, but "a `command` hook in settings or a plugin's hooks file can change Bash … calls without this denial", except when another call in the same response was changed or the command asks to run outside the sandbox (https://code.claude.com/docs/en/hooks#pretooluse-updatedinput-in-auto-mode).
- `additionalContext` is "String added to Claude's context alongside the tool result".
- Exit code 2 blocks the call and shows stderr to the model.
- A hook may run for 600 seconds by default. A hook that times out doesn't block the call, so the original command runs on the Sender, unless the hook sets `onFailure: "block"` (2.1.295 and later).
- Changelog entry 2.1.326: "Improved how a PreToolUse hook's `updatedInput` is kept when more than one hook answers a tool call."

### Codex

Source: `codex-rs/hooks/src/schema.rs`, `codex-rs/hooks/src/engine/output_parser.rs` and https://learn.chatgpt.com/docs/hooks.

- Hooks live in `hooks.json` in each config layer, such as `~/.codex/hooks.json`, or under `[hooks]` in `config.toml`. Project layers load only in a trusted project.
- The event is `PreToolUse` and the tool name is `Bash` for every shell call (`codex-rs/core/src/tools/hook_names.rs`). The command is one string in `tool_input.command`, not an argument list.
- Input fields include `session_id`, `turn_id`, `cwd`, `model`, `permission_mode`, `tool_name`, `tool_input` and `tool_use_id`. `cwd` is the command's working folder.
- The hook answers with `{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "allow", "updatedInput": {"command": "…"}, "additionalContext": "…"}}`. `updatedInput` without `"allow"` is rejected, and so is `"allow"` without `updatedInput`. `"ask"` is unsupported.
- Only the command string is replaced. The working folder and the other arguments stay as the model sent them (`codex-rs/core/src/tools/handlers/mod.rs`).
- `"allow"` doesn't skip approval. The rewritten command still goes through the rules described under [Codex rules and quoting](#codex-rules-and-quoting).
- `additionalContext` goes to the model and `systemMessage` is shown to the person as a warning. Exit code 2 with a reason on stderr blocks the call.
- Matching hooks start together, and when two rewrite the same command the one that finishes last wins: "the `PreToolUse` contract resolves competing rewrites by completion order" (`codex-rs/hooks/src/events/pre_tool_use.rs`). A block from any hook discards every rewrite.
- Codex stores each approved hook in `config.toml` under `[hooks.state."<file>:pre_tool_use:<group>:<handler>"]` with a `trusted_hash`. The hash covers the hook's entry: event, matcher, command string and timeout (`codex-rs/hooks/src/engine/discovery.rs`). A changed entry is "marked for review and skipped until trusted". The program the hook starts is not hashed, so a new `ibx` binary needs no new approval. The key holds the entry's position in the file, so moving the entry may also need approval. **Live test.**
- The default hook timeout is 600 seconds.

### Antigravity CLI

Source: https://antigravity.google/docs/hooks.

- Hooks live in `~/.gemini/config/hooks.json` for every project, `.agents/hooks.json` in a project, or a plugin. The docs say "Hooks in ~/.gemini/antigravity-cli/settings.json aren't loaded." The global file is shared with the Antigravity App and IDE.
- The file is keyed by a hook name: `{"<name>": {"PreToolUse": [{"matcher": "run_command", "hooks": [{"type": "command", "command": "…", "timeout": 30}]}]}}`. `matcher` is a regular expression on the tool name, and the command runs through `sh`.
- The event is `PreToolUse`, renamed from Gemini CLI's `BeforeTool` (https://antigravity.google/docs/cli/gcli-migration). The shell tool is `run_command`, with the arguments `CommandLine`, `WaitMsBeforeAsync`, `IsDaemon`, `BypassSandbox`, `NotificationTimeoutSeconds` and `toolSummary`. The docs list no working-folder argument. **Live test.**
- Input is camelCase. The command is at `toolCall.args.CommandLine`. Other fields include `cwd`, `conversationId`, `rootConversationId`, `workspacePaths`, `transcriptPath` and `hookEventName`.
- The hook answers with `overwrite`, which is "Replacement arguments merged (shallow top-level merge) into toolCall.args before execution. When arguments are modified, a notice naming the changed keys is prepended to the tool result." `{"overwrite": {"CommandLine": "ibx '…'"}}` keeps the other arguments, and the model sees a notice that `CommandLine` changed.
- `decision` defaults to `allow`, which hands the call on to other hooks and the normal permission check. Before 1.5.30 an answer holding only `overwrite` was treated as a denial. Other values are `auto_approve`, `deny`, `ask`, `force_ask` and `deny_unless_prior_grant`. `permissionOverrides` adds rules for this call, such as `["command(npm test)"]`.
- `PreToolUse` has no field that adds context for the model. `PostToolUse` can replace the tool's output with `overwriteResult` from 1.5.21.
- Exit code 2 doesn't block. A hook blocks only by exiting 0 with a JSON decision. Since 1.5.25 every failure is ignored: "a missing or non-executable binary, a non-zero exit code, a timeout, invalid JSON output, or an unrecognized decision string". A broken hook leaves the original command to run on the Sender.
- The hook timeout is 30 seconds by default. On a timeout the CLI kills the hook's whole process group (changelog 1.5.14, https://antigravity.google/docs/changelog).
- The docs don't say whether the permission check sees the original or the rewritten command. **Live test.**
- The docs mention no new approval when the global `hooks.json` changes. A project's `.agents/hooks.json` loads only in a trusted folder (https://antigravity.google/docs/workspace-trust), and a plugin asks again when an update changes its hooks (https://antigravity.google/docs/permissions). Whether editing a hook in a trusted project asks again is a **live test**.
- The docs don't say whether hooks run under `--dangerously-skip-permissions`. **Live test.**

Gemini CLI uses `hookSpecificOutput.tool_input`, blocks on exit code 2 and waits 60 seconds for a hook (https://github.com/google-gemini/gemini-cli/blob/main/docs/hooks/reference.md). None of that applies to Antigravity CLI.

## Hooks in subagents

- **Claude Code runs them.** "When a subagent calls a tool, tool events such as `PreToolUse` and `PostToolUse` fire the same configured hooks as in the main conversation, and the input carries the `agent_id` and `agent_type` common input fields" (https://code.claude.com/docs/en/hooks#hook-locations). In auto mode an `"allow"` from a hook defined in a skill or subagent is ignored. A hook in `settings.json` is not affected (https://code.claude.com/docs/en/permissions#hook-approvals-in-auto-mode).
- **Codex runs them.** A spawned subagent's tool calls go through the same tool registry, and the input carries `agent_id` and `agent_type` for it (`codex-rs/core/src/hook_runtime.rs`). `session_id` is the parent's. The docs list only `Interrupt` and `SessionEnd` as skipped for subagents.
- **Antigravity CLI probably runs them. Live test.** The docs describe `rootConversationId` as seen "In a subagent", equal to `conversationId` at the top level, and changelog 1.5.22 fixed hooks "omitting rootConversationId (including inside subagents)". No sentence says outright that a global `PreToolUse` hook fires for a subagent's `run_command`. A subagent can also declare its own hooks (https://antigravity.google/docs/subagents).

## Time limit for one command

- **Claude Code** waits 2 minutes by default and 10 at most, set by `BASH_DEFAULT_TIMEOUT_MS` and `BASH_MAX_TIMEOUT_MS` (https://code.claude.com/docs/en/tools-reference#timeout-and-output-limits). At the limit it moves the command to the background rather than killing it: "Command did not complete within its 120s timeout and was moved to the background". `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1` makes it stop the command instead. A background subagent's command can move after 3 minutes. Background commands have no limit in a session a person works in. Unattended sessions such as `-p` or the SDK allow 30 minutes by default. The docs describe no extension for printed output. **Live test** if ibx relies on that.
- **Codex** returns early and checks back. `exec_command` waits `yield_time_ms`, 10 s by default and between 0.25 and 30 s, then returns "Process running with session ID …" and leaves the process running. The model polls it with empty `write_stdin` calls, each waiting 5 to 300 s; `background_terminal_max_timeout` in `config.toml` changes the 300 s cap (`codex-rs/core/src/unified_exec/mod.rs`, `codex-rs/core/src/tools/handlers/shell_spec.rs`). The process has no wall-clock limit. Codex kills it when the session ends, when the person cleans background terminals, or when more than 64 are open. If managed settings turn unified exec off, the command is killed after `timeout_ms`, 10 s by default. No code makes the model abandon a command and send it again, so that is model behaviour. **Live test.**
- **Antigravity CLI** documents no limit for `run_command`. **Live test.** The model picks `WaitMsBeforeAsync`, after which the command moves to the background, and `NotificationTimeoutSeconds` makes the CLI tell the model that the command is still running (changelog 1.5.17). The SDK's `RunCommandConfig.timeout_seconds` defaults to 600 seconds (https://antigravity.google/docs/sdk/tools), and the docs don't say whether the CLI applies it or what happens then. Headless `-p` runs have no limit unless `--print-timeout` is set.

## SSH inside each sandbox

ibx connects to Machines with the person's `ssh`, its agent through `SSH_AUTH_SOCK`, and shared connections through a ControlMaster socket. None of the three sandboxes allows that on Linux, so ibx has to run outside them.

### Claude Code

The sandbox is bubblewrap with no network namespace of its own, plus HTTP and SOCKS proxies that filter by domain (https://github.com/anthropic-experimental/sandbox-runtime/blob/main/README.md#network-isolation-architecture).

- Plain `ssh` fails. Such programs "ignore the sandbox network proxy" and fail with `Network is unreachable` or similar (https://code.claude.com/docs/en/sandbox-troubleshooting#a-database-client-ssh-or-dig-cant-reach-an-allowed-host). The sandbox tunnels ssh only for git.
- The SSH agent is blocked: "use a key file, because the SSH agent's socket is blocked by default." On Linux "the sandbox's seccomp filter blocks `socket(AF_UNIX, ...)` calls". The only opening is `sandbox.network.allowAllUnixSockets`, which also opens the Docker socket (https://code.claude.com/docs/en/settings-reference#sandbox-network-allowallunixsockets). `allowUnixSockets` is ignored on Linux.
- Shared connections fail, both new and existing: "ssh creates an AF_UNIX socket for the mux client before connecting, and the seccomp filter blocks socket(AF_UNIX, ...)" (`test/sandbox/integration.test.ts` in sandbox-runtime).
- From 2.1.341 the sandbox hides `~/.ssh` except `known_hosts`, `allowed_signers` and public keys (https://code.claude.com/docs/en/sandbox-reference#credentials-hidden-by-default).
- Ways out: `sandbox.excludedCommands`, such as `"ibx *"`, which applies "only when they cover every command in it", or `dangerouslyDisableSandbox: true`, which needs `sandbox.allowUnsandboxedCommands`, on by default. Excluded commands still go through the permission check. Hooks themselves run outside the sandbox (https://code.claude.com/docs/en/sandboxing).
- `excludedCommands` is matched against the command a hook returns: with `"ibx run *"` excluded, a rewritten call ran outside the sandbox (live check). Whether a hook can set `dangerouslyDisableSandbox` in `updatedInput` is a **live test**.
- The sandbox needs `bwrap` and `socat`. When either is missing, Claude Code prints a warning and runs every command without a sandbox.

### Codex

On Linux the sandbox is bubblewrap with seccomp.

- In `workspace-write` mode `network_access` is off by default (`codex-rs/config/src/types.rs`). seccomp then denies `connect`, `bind` and `listen` for every socket family, and bubblewrap adds `--unshare-net` (`codex-rs/linux-sandbox/src/seccomp.rs`). The SSH agent, shared connections and port 22 are all unreachable.
- The root is mounted read-only apart from the writable roots, so ssh can't create a ControlMaster socket or update `known_hosts` under `~/.ssh` (`codex-rs/linux-sandbox/README.md`).
- With `network_access = true` the source installs no network filter. In the live check the SSH agent, a direct connection, an existing shared connection and a new ControlMaster socket under `/tmp` all worked, but only with `ssh -F /dev/null`. Without it ssh stopped at once with `Bad owner or permissions on /etc/ssh/ssh_config.d/20-systemd-ssh-proxy.conf`, because the sandbox's user namespace shows root's files under another owner. systemd installs that file; the check ran with systemd 262.2.
- A command that every rule allows runs outside the sandbox. The docs say allow means "Run the command outside the sandbox without prompting" (https://learn.chatgpt.com/docs/agent-configuration/rules), and the code skips the sandbox "only when every parsed command segment is explicitly allowed by execpolicy" (`codex-rs/core/src/exec_policy.rs`). A permission profile with paths denied for reading keeps the sandbox even then (`codex-rs/core/src/tools/sandboxing.rs`).

### Antigravity CLI

On Linux the sandbox uses kernel namespaces that "isolate the filesystem, hide host processes, and cut off networking" (https://antigravity.google/docs/sandbox).

- It is on by default from 1.5.7, because the default `agentMode` of `"auto"` turns it on. It is offered only to personal accounts and only where unprivileged user namespaces work. A section of https://antigravity.google/docs/settings still says it is off by default; that text predates 1.5.7.
- "~/.ssh … and user configuration folders (~/.config …) are blocked by default, and network access is limited to domains you've approved." Traffic leaves through the CLI's HTTP proxy. The docs say nothing about `SSH_AUTH_SOCK`, ControlMaster sockets or port 22, but with `~/.ssh` hidden and only HTTP going out, ssh should fail. **Live test.**
- Ways out: a `command(...)` rule in `permissions.allow` of `~/.gemini/antigravity-cli/settings.json`, since "A command allow rule lets a matching command run without prompting, inside or outside the sandbox". Business and enterprise accounts use `unsandboxed(...)`. The model can also ask to bypass the sandbox through `run_command`'s `BypassSandbox` argument. **Live test:** whether a hook that sets `BypassSandbox` in `overwrite` is obeyed.

## Codex rules and quoting

Codex runs a command as `bash -lc '<command>'` and falls back to bash when the login shell is one it doesn't know, such as fish (`codex-rs/shell-command/src/shell_detect.rs`). Before matching rules it parses the script with tree-sitter-bash in `codex-rs/shell-command/src/bash.rs`, which accepts:

- only plain words, quoted strings, numbers and concatenations, joined by `&&`, `||`, `;` and `|`;
- no unquoted word holding `{ } * ? [ ] \ ~ ^ # $` or a backtick;
- no double-quoted string holding an expansion or an escape.

When the parse fails, Codex matches the whole `["/bin/bash", "-lc", "<script>"]`, so a rule for `["ibx"]` can't match it (`codex-rs/core/src/exec_policy.rs`). A rule matches a prefix of the arguments, and an absolute path to `ibx` matches by its base name.

Each form was parsed with the same tree-sitter versions as Codex 0.179.0, without running Codex:

| Command | Rule for `ibx` matches |
|---|---|
| `ibx 'pnpm test'` | Yes |
| `ibx "pnpm test"` | Yes |
| `ibx 'a' 'b'` | Yes |
| `ibx --b64 cG5wbQ==`, with `+` or `/` in the text too | Yes |
| `ibx '…'` with `$(…)`, backticks, newlines, `;`, `&&`, `\|`, `>` or `#` inside the single quotes | Yes, as one argument |
| `ibx "$VAR"` or any expansion inside double quotes | No |
| `ibx $'it\'s'` | No |
| `ibx 'it'\''s'` | No |
| `FOO=1 ibx '…'` | No |
| `cd /x && ibx '…'` | The `ibx` part matches, but `cd` has no rule, so the whole command stays in the sandbox |

Codex accepts every form that has nothing but `ibx` followed by single-quoted or plain words. A single quote inside the command needs `--b64`, because the usual `'\''` escape fails to parse. Codex ignores these rules for models listed in managed `auto_review.ignore_rules` and for its "cyber" models (`codex-rs/core/src/session/turn_context.rs`). Project rules in `.codex/rules` load only in a trusted project. Codex loads every `.rules` file in the `rules` folder of each config layer, such as `~/.codex/rules`, and writes its own "always allow" answers to `default.rules` there (`codex-rs/core/src/exec_policy.rs`). `codex execpolicy check --rules FILE WORD…` shows the decision for a list of words without starting a session.

## Live check

Run on 2026-12-18 with Claude Code 2.1.352 and Codex 0.179.0 on a CachyOS Sender, a development build of ibx, and one Machine reached over SSH. Each agent got its own settings folder and the hook from `ibx hook install`, and was asked to run a heavy test command.

| Check | Claude Code | Codex |
|---|---|---|
| Sent command ran on the Machine and appeared in `ibx log` under the agent's name | Yes | Yes |
| Hook used before it is trusted | Not needed | No: Codex skipped it and ran the command in its sandbox, as `ibx hook install` says |
| Sandbox on, no way out for ibx | Exit code 125. ibx stopped before SSH, because the sandbox makes its state folder read-only | Not tried |
| Sandbox on, with the opening `ibx hook install` names | `"ibx run *"` in `sandbox.excludedCommands`: ran on the Machine | The rule in `rules/ibx.rules`, `workspace-write` mode: ran on the Machine without asking |
| A sent command holding `$(…)`, `\|`, `&&` and double quotes | Not tried | Matched the rule and ran on the Machine |
| Command the Chooser gave to the Sender | Not tried | Handed back. Codex ran it again with `IBX_LOCAL`, in its own sandbox, and ibx logged it as kept local with the reason |
| ssh inside the sandbox: direct connection, SSH agent, existing and new shared connection | All four failed: no name resolution, and `Operation not permitted` for the agent and both shared connections | All four failed with `network_access` off. With it on, see [Codex](#codex) |

Haiku read the note ibx adds to a sent command as a sign that the result might not match the local Checkout, and offered to run the command again locally.

## Corrections to the spec

Three of the spec's notes on agent limits differ from the sources:

- Claude Code doesn't stop waiting after 2 minutes. It moves the command to the background, and the agent can read the rest later.
- Codex hashes the hook's entry, not the program it starts. Changing the hook's command string or timeout needs a new approval, and a new `ibx` binary doesn't.
- No Codex code abandons a command and sends it again. Any resending comes from the model.

# Codex runs ibx outside its sandbox by one narrow rule, and gets commands for the Sender back

Codex's sandbox blocks SSH ([agent hooks](../agent-hooks.md#codex)), so a command routed to ibx only works if Codex runs ibx outside it. `internal/codex` is the adapter: `ibx hook codex` turns Codex's `PreToolUse` message into a `routing.Request` and the decision into Codex's reply, and `ibx agent install|remove codex` writes the hook and the sandbox rule into Codex's settings folder (`CODEX_HOME`, or `~/.codex`).

## The reply

A sent command comes back as `permissionDecision: "allow"` with `updatedInput.command`, since Codex rejects either one without the other. Advice goes in `additionalContext`, with no decision, so the command runs as written. A meaningless keep-local reason is a `deny` with the explanation as the reason, which Codex shows the model. When Routing itself fails, the hook leaves the command alone and puts the error in `systemMessage`, so the person sees it and the command stays in the sandbox.

## A narrow rule

The rule allows only `ibx run --agent codex --sandboxed …`. The hook's call always takes that form (`routing.SandboxedCall`), and Codex matches it because it is only plain and single-quoted words ([ADR 0025](0025-routing-reads-the-command-as-shell.md#the-rewritten-command)). A rule for every `ibx` would also let `ibx run` execute a command on the Sender outside the sandbox, and would cover any other ibx command an agent writes. The rule lives in its own file, `rules/ibx.rules`, because Codex loads every `.rules` file in that folder and `default.rules` belongs to Codex's own "always allow" answers.

## Commands for the Sender are handed back

`--sandboxed` tells `ibx run` that the agent sits in a sandbox. Such a Run never executes on the Sender: where `ibx run` would otherwise run the command here, such as outside a git repository, it exits with 125 ([ADR 0010](0010-ibx-failures-exit-with-125.md)) and prints the command again with an `IBX_LOCAL` reason in front, so the agent runs it itself and Routing keeps it in the sandbox. Code that later lets the Sender take Runs (story 24) has to honour `run.Request.Sandboxed` the same way.

## Consent

`ibx agent install codex` shows the rule's exact text and file, explains that every command sent through ibx leaves the sandbox too, and adds the rule and the hook only after a yes. It asks only in an interactive terminal, for the reason in [ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md): an agent can't agree by piping `yes`. Consent is recorded by the rule file itself. While it holds exactly ibx's rule, a later install, such as one after an update, doesn't ask again; a different rule asks again, so a person never agrees to text they haven't seen.

## What ibx tells the person

- **Approval in Codex.** Codex skips a new or changed hook until the person trusts it in `/hooks`, keyed by the hook's place in `hooks.json` and a hash of its entry. ibx can't recompute that hash, so it says approval is needed when it added the entry, changed its command or timeout, or finds no `trusted_hash` under the entry's key in `config.toml`. The hook's command is the absolute path of the ibx that installed it, so installing from another place changes the entry and needs approval again; updating the program in place doesn't.
- **Other hooks.** When two hooks rewrite one command, the one that finishes last wins. ibx can't tell which hooks rewrite, so it names every other `PreToolUse` hook in `hooks.json` and `config.toml` whose matcher can match `Bash`.

The entry is edited in place, so reinstalling keeps its position, and other hooks and keys in `hooks.json` are kept.

## Considered options

- **Telling `ibx run` from the agent's name that it is sandboxed.** Rejected because Antigravity CLI is sandboxed only sometimes, and Codex can run without a sandbox; the adapter that knows says so in the call.
- **Refusing a Sender command in the hook instead.** The hook already keeps local whatever Routing keeps local, but only `ibx run` knows where a Run ends up, so the guarantee has to sit there.
- **A `--yes` option for scripted installs.** Rejected because an agent could pass it.

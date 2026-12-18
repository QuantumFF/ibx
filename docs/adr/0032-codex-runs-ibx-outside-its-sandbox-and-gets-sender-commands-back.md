# Codex runs ibx outside its sandbox by one narrow rule, and gets commands for the Sender back

Codex's sandbox blocks SSH ([agent hooks](../agent-hooks.md#codex)), so a command routed to ibx only works if Codex runs ibx outside it. `internal/hooks/codex` is the adapter: `ibx hook codex` turns Codex's `PreToolUse` message into a `routing.Request` and the decision into Codex's reply, and `ibx hook install codex` and `ibx hook remove codex` write and remove the hook and the sandbox rule in Codex's settings folder (`CODEX_HOME`, or `~/.codex`).

## The reply

A sent command comes back as `permissionDecision: "allow"` with `updatedInput.command`, since Codex rejects either one without the other, and with Routing's note on where the command ran in `additionalContext`. Advice goes in `additionalContext`, with no decision, so the command runs as written. A meaningless keep-local reason is a `deny` with the explanation as the reason, which Codex shows the model. When Routing itself fails, the hook leaves the command alone and puts the error in `systemMessage`, so the person sees it and the command stays in the sandbox.

## A narrow rule

The rule allows only `ibx run --agent codex --sandboxed …`. The hook's call always takes that form, and Codex matches it because it is only plain and single-quoted words ([ADR 0025](0025-routing-reads-the-command-as-shell.md#the-rewritten-command)). A rule for every `ibx` would also let `ibx run` execute a command on the Sender outside the sandbox, and would cover any other ibx command an agent writes. The rule lives in its own file, `rules/ibx.rules`, because Codex loads every `.rules` file in that folder and `default.rules` belongs to Codex's own "always allow" answers.

## Commands for the Sender are handed back

This is how ibx keeps the commands of every agent whose sandbox it leaves off the Sender; Antigravity CLI does the same ([ADR 0031](0031-antigravity-cli-hook-answers-with-a-merge-and-a-sandbox-rule.md#handing-commands-back)).

The hook of such an agent sets `routing.Request.Sandboxed`, and the call then carries `--sandboxed` after the agent's name. `ibx run --sandboxed` never executes on the Sender: where `ibx run` would otherwise run the command here, such as outside a git repository, it exits with 125 ([ADR 0010](0010-ibx-failures-exit-with-125.md)) and prints the command again with an `IBX_LOCAL` reason in front, so the agent runs it itself and Routing keeps it in the sandbox. Code that later lets the Sender take Runs (story 24) has to honour `run.Request.Sandboxed` the same way.

The agent's rule names the option, so the two guarantees meet in the one call: what the rule lets out of the sandbox is exactly what `ibx run` refuses to run here. A call without the option, which a person or an agent can still write, stays in the sandbox like any other command. The hook sets the option on every call, not only when the sandbox is on, because it can't see whether it is: Codex can run without one, and Antigravity CLI's `--sandbox` flag leaves no trace in its settings. Without a sandbox the cost is small, since Routing already keeps a command outside a Checkout local, so a hand-back happens only in rare cases, such as a folder that stops being a Checkout between the hook and the Run.

## Consent

`ibx hook install codex` shows the rule's exact text and file, explains that every command sent through ibx leaves the sandbox too, and adds the rule and the hook only after a yes. It asks only in an interactive terminal, for the reason in [ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md): an agent can't agree by piping `yes`. Consent is recorded by the rule file itself. While it holds exactly ibx's rule, a later install, such as one after an update, doesn't ask again; a different rule asks again, so a person never agrees to text they haven't seen.

## What ibx tells the person

- **Approval in Codex.** Codex skips a new or changed hook until the person trusts it in `/hooks`, keyed by the hook's place in `hooks.json` and a hash of its entry. ibx can't recompute that hash, so it says approval is needed when it added the entry, changed its command or timeout, or finds no `trusted_hash` under the entry's key in `config.toml`. The hook's command is the absolute path of the ibx that installed it, so installing from another place changes the entry and needs approval again; updating the program in place doesn't.
- **Other hooks.** When two hooks rewrite one command, the one that finishes last wins. ibx can't tell which hooks rewrite, so it names every other `PreToolUse` hook in `hooks.json` and `config.toml` whose matcher can match `Bash`.

The entry is edited in place through `internal/hooks/jsonfile`, so reinstalling keeps its position, and with it the key Codex trusts it under, and other hooks and keys in `hooks.json` keep their order and text.

## Considered options

- **A record per agent in ibx's state folder, written when the rule is added and checked by `ibx run --agent NAME`.** Antigravity CLI's first version did this. Rejected because the rule then has to let every `ibx run` out, so a call that ibx doesn't treat as sandboxed, such as one with another agent's name or none, leaves the sandbox and runs on the Sender; the record also outlives a rule that the person deletes by hand. The option travels with each call, where the rule can see it.
- **Telling `ibx run` from the agent's name alone that it is sandboxed.** Rejected for the same reason: the rule can't match on what `ibx run` decides later.
- **Refusing a Sender command in the hook instead.** The hook already keeps local whatever Routing keeps local, but only `ibx run` knows where a Run ends up, so the guarantee has to sit there.
- **A `--yes` option for scripted installs.** Rejected because an agent could pass it.

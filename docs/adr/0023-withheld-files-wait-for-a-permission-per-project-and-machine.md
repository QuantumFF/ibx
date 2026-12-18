# Withheld Files wait for a permission for each Project and Machine

A Withheld File stays on the Sender until a person allows the Project's Withheld Files on one Machine (stories 15 to 19). The rule that says which files are withheld is in `internal/withheld`, the permissions are in `internal/permission`, and Push, Pull and the removal of copies are in `internal/checkoutsync`.

## Which files are withheld

`.env` and `.env.*` are withheld in every Project, except `.env.example`, `.env.sample` and `.env.template`, which are templates that Projects commit without secrets and that tools read. `withheld` in the Project settings ([ADR 0012](0012-project-settings-in-ibx-toml.md)) adds patterns; a Project can't remove a default. A pattern without a `/` matches a file or folder name at any depth, and one with a `/` matches a path from the root of the Checkout, as in `.gitignore`. A matching folder withholds everything inside it. A pattern a Project adds withholds a template too, so a Project that keeps secrets in `.env.example` can say so.

`.env` is usually ignored by git, and ignored files are not copied ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)). The list of files to send therefore adds the ignored files that the patterns match, from a second `git ls-files --ignored --directory` limited to the patterns. `--directory` reports an ignored folder without walking it, so `node_modules` costs nothing, and a `.env` inside an ignored folder is not a Withheld File but an ignored file, which never travels. A Withheld File that git tracks is withheld all the same. Its committed content still reaches every Machine inside the git objects of the Mirror; ibx doesn't try to hide it, since a commit is already in every clone's history, and only the file in the working tree is withheld.

## Telling the agent

When the Machine didn't get some Withheld Files, the Run ends with one `ibx: ` line that names them and the command a person runs to allow them, so an agent doesn't mistake a missing secret for a broken test and knows what to ask for. The line comes after every such Run, because the agent may have forgotten the last one.

## The permission

A permission is one pair of a Project and a Machine, kept in `permissions.json` in the Sender's state folder, with the time it was given. The Project's identity is the one from ADR 0012, so a permission covers every Checkout of the Project, worktrees included. The same permission covers the Project's Project Secrets, as the spec's table of approvals asks: a person trusts a Machine with a Project's secrets or doesn't, and two questions for the same Machine would only ask twice. `Store` has four operations, `Allowed`, `Allow`, `Withdraw` and `List`, so Project Secrets and the dashboard use it as it is.

`ibx permission allow MACHINE` gives a permission only when standard input is a terminal, after showing the Withheld Files the Checkout has. Without a terminal it fails with a message that names the command for a person to run. Withdrawing needs no terminal, because it only takes something away.

## Withdrawing

The sync record of each Mirror ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)) names its Machine, Project and Mirror, and marks each file that was withheld when it was sent. `ibx permission withdraw MACHINE` removes the permission first, so nothing more is sent, and then deletes the marked files from every Mirror of the Project on that Machine through `ibx helper remove`. If the Machine can't be reached, the command says so and fails, and running it again finishes the job. A push without a permission also deletes any marked file, and any recorded file that the patterns now match, so a Project that starts withholding a file it once sent removes it at its next Run.

## Never coming back

Pull skips Withheld Files, both changes and deletions, whether or not they were allowed. A Run that writes a `.env` keeps it on the Mirror, and the Sender's file never changes. The Run's version stays on the Mirror until the Sender's file changes and is sent again.

## Considered options

- **rsync exclude rules, as the Bash version did.** Rejected because the Sender then never learns which files were left out, so it can't name them, and an exclude rule can't delete a copy once the permission is gone.
- **A permission for each Checkout.** Rejected because story 18 asks for one question for all worktrees.
- **Separate permissions for Withheld Files and Project Secrets.** Rejected for the reason above; the spec asks once for each Project and Machine.
- **Keeping permissions in the keyring.** Rejected because a permission is not secret, and a locked or missing keyring would then block Runs that need no secrets.

## Consequences

- An agent can't give a permission by piping `y` into the command; it can only ask its person.
- Copies on a Machine that is never reached again stay there; removing the Machine from the Pool will delete its Mirrors.
- Patterns use Go's `path.Match`, which has no `**`; a folder pattern covers what `**` would.

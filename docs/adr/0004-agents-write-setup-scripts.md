# Agents write Setup Scripts and ibx replays them

A Machine needs a Project's tools before it can take its Runs. The user's agent works out the steps once and saves them as a Setup Script. ibx replays the script on other Machines and when the Project's dependencies change, and an agent is needed again only if it fails. Scripts install into the home folder freely, and each `sudo` command waits for a person's approval.

## Considered options

- **An agent sets up every Machine each time.** Rejected because it costs tokens, lets Machines drift apart, and leaves a new Machine unusable until someone opens an agent.
- **Every Run in a container.** Rejected because it needs Docker and an image for each Project, and it makes tests that start their own containers harder. It could return as a Project setting.
- **Built-in support for each package manager, as in the Bash version.** Rejected by [ADR 0001](0001-general-tool-for-one-persons-machines.md).

## Consequences

- A Setup Script that arrives through a clone or pull could run anything, so ibx asks a person to approve it first.

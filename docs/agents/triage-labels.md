# Triage Labels

The skills speak in terms of five canonical triage roles. This file maps those roles to the actual label strings used in this repo's issue tracker.

| Label in mattpocock/skills | Label in our tracker | Meaning                                  |
| -------------------------- | -------------------- | ---------------------------------------- |
| `needs-triage`             | `needs-triage`       | Maintainer needs to evaluate this issue  |
| `needs-info`               | `needs-info`         | Waiting on reporter for more information |
| `ready-for-agent`          | `ready-for-agent`    | Fully specified, ready for an AFK agent  |
| `ready-for-human`          | `ready-for-human`    | Requires human implementation            |
| `wontfix`                  | `wontfix`            | Will not be actioned                     |

When a skill mentions a role (e.g. "apply the AFK-ready triage label"), use the corresponding label string from this table.

## Size labels

Every spec and ticket carries exactly one size label estimating implementation effort:

| Label | Rough effort |
| ----- | ------------ |
| `XS`  | under half a day |
| `S`   | about a day |
| `M`   | 2–3 days |
| `L`   | about a week |
| `XL`  | 1–2 weeks |
| `XXL` | more than 2 weeks; split before implementing |

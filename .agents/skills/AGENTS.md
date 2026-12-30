# Shared Maintainer Skills

Before running Crabbox proof, install the
[pinned Crabbox skill](https://github.com/openclaw/crabbox/blob/6b3bbea1b6b999e440c5f945280e2a58841602f9/skills/crabbox/SKILL.md)
with GitHub CLI.

Use the agent's configured skills directory with `--dir` if it differs from
the example. If a `crabbox` directory or symlink already exists, move the entry
outside the agent's skill discovery paths and leave any symlink target in place.
Confirm the `crabbox` entry is absent before running the command.

```sh
gh skill install openclaw/crabbox skills/crabbox --pin 6b3bbea1b6b999e440c5f945280e2a58841602f9 --dir "$HOME/.agents/skills"
```

Read the complete installed `~/.agents/skills/crabbox/SKILL.md` and its required
references before use. Honor an alternate installation location configured by
the operator. If the skill is missing, report that prerequisite.

Repository test, platform, live-access, and approval rules still apply. Installing
a skill grants no credentials or authority to run remote or live operations.
Follow the [source comment rules](../../AGENTS.md#source-comments) for repository-owned tooling.
Send shared Crabbox workflow changes to [openclaw/crabbox](https://github.com/openclaw/crabbox).

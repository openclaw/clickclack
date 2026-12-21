---
title: ClickClack
description: Run a ClickClack server and use the web app, desktop clients, CLI and TypeScript SDK.
permalink: /
---

# ClickClack

ClickClack is a self-hostable chat service for people and bots. The Go server
embeds the web app and uses SQLite and local uploads by default. You can also
use [hosted chat](https://app.clickclack.chat) or [install a release](install.md).

## Local demo

From a [source checkout](install.md#from-source), start a loopback-only server
with development authentication enabled.

```sh
pnpm install --frozen-lockfile
pnpm build
go run ./apps/api/cmd/clickclack serve --addr 127.0.0.1:8080 --data ./data/demo --dev-bootstrap=true
```

Open [local chat](http://127.0.0.1:8080/app). An empty demo database starts
with a local owner, workspace and channel. Development authentication is off
by default. Keep it off on shared servers.

Use the [quickstart](quickstart.md) to create your own account and post as a bot.

## What's in the box

| Feature | Doc |
| --- | --- |
| Channels, messages, topics, pins, mentions, edits | [Messages](features/messages.md) |
| Threads, one level deep | [Threads](features/threads.md) |
| Personal message and thread reminders | [Follow-ups](features/followups.md) |
| Restricted channels | [Channel audiences](features/channel-audiences.md) |
| Embedded channels and threads | [Embedded threads](features/embedding.md) |
| Reactions | [Reactions](features/reactions.md) |
| Realtime over WebSocket with cursor recovery | [Realtime](features/realtime.md) |
| Full-text search | [Search](features/search.md) |
| File uploads and previews | [Uploads](features/uploads.md) |
| Workspace-scoped direct messages | [Direct messages](features/dms.md) |
| Human and bot identities | [Bots](features/bots.md) |
| Creating and installing bot tokens | [Bot installs](bot-installs.md) |
| Profile settings, handles, avatars | [Profiles](features/profiles.md) |
| Reuse OpenClaw profile names and avatars | [Identity mapping](features/identity-sync.md) |
| Magic-link auth, GitHub OAuth, dev fallback | [Auth](features/auth.md) |
| Web push to phones with no third-party account | [Push notifications](features/push-notifications.md) |
| Native macOS, Windows, and Linux clients | [Desktop apps](desktop.md) |
| Guest waiting-room roles, approvals, timeouts, blocks | [Moderation](features/moderation.md) |
| Mattermost-shaped webhooks and slash commands | [Integrations](features/integrations.md) |
| TypeScript SDK + bot example | [SDK](sdk.md) |

## Operate it

- [CLI](cli.md) — server, admin, backup/export, and remote chat client
  commands.
- [Agent-friendly CLI](agent-friendly-cli.md) — scriptable chat client commands
  for humans, agents, and CI jobs.
- [Configuration](configuration.md) — flag/env/file precedence.
- [Deployment](deployment.md) — single binary, Docker, data layout, OAuth.
- [FakeCo staging](fakeco.md) — isolated small-VM chat, synthetic seed, OpenClaw canary, and teardown.
- [Bot installs](bot-installs.md) — create bot identities and wire their
  tokens into OpenClaw or SDK runtimes.
- [Development](development.md) — pnpm scripts, monorepo layout, gates.
- [Desktop apps](desktop.md) — native behavior, self-hosted connections, builds, and security.
- [Releasing](releasing.md) — GoReleaser targets, artifacts, and tag flow.

## Look under the hood

- [Architecture](architecture/overview.md) — durable vs realtime, where each
  layer lives.
- [API overview](api/overview.md) — REST/WebSocket surface, auth headers.
- [Data model](data-model.md) — tables, IDs, thread invariants.
- [SPEC.md](https://github.com/openclaw/clickclack/blob/main/SPEC.md) — locked
  V1 decisions, milestones, open questions.

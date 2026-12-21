---
title: Quickstart
description: Start a local ClickClack server, create an owner, and post as a human and a bot.
---

# Quickstart

Run these commands from a [source checkout](install.md#from-source) in a POSIX shell with
`jq`. Use a fresh local database so the first account is yours. An existing
database keeps its original owner when you rerun `admin bootstrap`.

## Start the server

In the first terminal, build the client and server and bind to loopback.
The commands below use a separate directory under `data/`.

```sh
pnpm install --frozen-lockfile
pnpm build
mkdir -p ./data
go build -o ./data/clickclack ./apps/api/cmd/clickclack
./data/clickclack serve --addr 127.0.0.1:8080 --data ./data/quickstart
```

Leave the server running. Open [the app](http://127.0.0.1:8080/app) for the
sign-in screen. For a throwaway session that signs in automatically, use the
[local demo](README.md#local-demo) in a separate directory instead.

## Create an owner and sign in to the CLI

In a second terminal at the repository root, bootstrap the owner, default
workspace and `general` channel. Use the same data directory as the server.

```sh
export CLICKCLACK_SERVER=http://127.0.0.1:8080
export CLICKCLACK_DATA=./data/quickstart
OWNER=$(./data/clickclack admin bootstrap --name "Ari" --email ari@example.test)
TOKEN=$(./data/clickclack admin magic-link create --email ari@example.test)
SESSION=$(./data/clickclack login --magic-token "$TOKEN" --plain --no-store)
unset TOKEN
```

The one-time token signs in the CLI. The browser has its own session.
`--no-store` keeps the session out of your saved CLI configuration.

## Post as the owner

```sh
CONTEXT=$(CLICKCLACK_TOKEN="$SESSION" ./data/clickclack status --channel general --json)
WORKSPACE=$(printf '%s' "$CONTEXT" | jq -er .workspace.id)
CHANNEL=$(printf '%s' "$CONTEXT" | jq -er .channel.id)
CLICKCLACK_TOKEN="$SESSION" ./data/clickclack send --channel "$CHANNEL" "Hello from Ari"
```

## Post as a bot

Create a service bot in the same workspace. The [SDK example](sdk.md)
uses the bot's own token to post one message.

```sh
BOT=$(./data/clickclack admin bot create --workspace "$WORKSPACE" \
  --created-by "$OWNER" --name "Demo bot" --handle demo-bot --scopes bot:write --plain)
CLICKCLACK_URL="$CLICKCLACK_SERVER" CLICKCLACK_TOKEN="$BOT" \
  CLICKCLACK_CHANNEL_ID="$CHANNEL" CLICKCLACK_TEXT="Hello from the bot" \
  pnpm --filter @clickclack/example-bot start
CLICKCLACK_TOKEN="$SESSION" ./data/clickclack messages list --channel "$CHANNEL"
unset BOT SESSION CONTEXT OWNER WORKSPACE CHANNEL CLICKCLACK_SERVER CLICKCLACK_DATA
```

Check that both messages appear, then stop the server with Ctrl+C. Unsetting
the variables clears the shell values. It does not revoke issued credentials.
For a long-lived instance, review [authentication](features/auth.md),
[bot installs](bot-installs.md), and [deployment](deployment.md).

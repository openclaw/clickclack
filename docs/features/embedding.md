---
read_when:
  - embedding a ClickClack thread or channel in another application
  - configuring frame-ancestors for embedded pages
---

# Embedded threads and channels

ClickClack exposes a minimal thread-only page for docking a conversation in an
iframe. It contains the root message, replies, the normal thread composer, and
live updates, but none of the workspace rail, sidebar, or full-app top bar.

It also exposes a channel embed with the shared message renderer, paginated
history, nonce-idempotent composer, and realtime cursor recovery. Its slim
header names the channel and links back to the canonical full ClickClack view.
Authenticated users can edit their own thread roots, replies, and channel
messages inline; the embeds use the same draft, error, and realtime
reconciliation behavior as the full app.

The channel composer shares the full app's formatting and GIF controls. Select
text to apply bold, italic, inline code, a code block, or a link; without a
selection, the control inserts a placeholder at the caret. The GIF picker
searches the bundled reaction library and adds the selected GIF to the draft.
Press Escape or click GIF again to close it.

## URL

Use the public route IDs from a normal ClickClack thread URL:

```text
https://chat.example.com/embed/thread/{workspace_route_id}/{message_route_id}
```

For a whole channel, use the workspace and channel public route IDs:

```text
https://chat.example.com/embed/channel/{workspace_route_id}/{channel_route_id}
```

For example:

```text
https://chat.example.com/embed/thread/T01KR3EXAMPLE1234/M01KR3EXAMPLE1234
```

The message route ID must identify a thread-root message. The viewer resolves
both public IDs through the normal route API, then uses the existing thread and
realtime endpoints. Humans authenticate with their normal ClickClack session
cookie. A signed-out frame offers a link that opens ClickClack in a new tab and
automatically retries when focus returns after sign-in.

The channel route ID must be a public `C...` channel route. The channel embed
uses the same membership and guest-channel visibility checks as the full app;
archiving a channel does not invalidate its embed URL.

## Following the host theme

An embedding application can select the initial color mode without changing the
user's standalone ClickClack appearance:

```text
https://chat.example.com/embed/channel/T01/C01?theme=dark&hostOrigin=https%3A%2F%2Fcontrol.example.com
```

`theme` accepts `light` or `dark`. `hostOrigin` must be the exact HTTP(S) origin
of the parent window, without a path or trailing slash. The color mode applies
before the first paint and continues to take precedence when ClickClack loads the
user's account preferences.

For a custom palette, add `themeTokens` containing the JSON-encoded semantic
token object shown below. Set the parameter with
`url.searchParams.set("themeTokens", JSON.stringify(tokens))` so it is encoded
correctly. ClickClack validates each initial CSS value and applies its colors,
surfaces, borders, and corner radius before the first paint; snapshots larger
than 16 KiB are ignored.

After the iframe loads, the host can keep its full palette synchronized by
sending a complete `openclaw:widget-theme` snapshot to the ClickClack origin:

```ts
iframe.contentWindow?.postMessage(
  {
    type: "openclaw:widget-theme",
    mode: "dark",
    tokens: {
      surface: "#0e1015",
      card: "#161920",
      text: "#d4d4d8",
      accent: "#ff5c5c",
    },
  },
  "https://chat.example.com",
);
```

ClickClack accepts these messages only from the parent window at `hostOrigin`.
Tokens update the embedded document only; they are not written to local storage
or the user's account. Send another full snapshot whenever the host theme
changes. Omitted tokens return to ClickClack's own theme defaults.

## Allowing a host to frame ClickClack

Only `/embed/*` HTML responses receive a frame policy. With no configuration,
the response is restricted to:

```http
Content-Security-Policy: frame-ancestors 'self'
```

Add the exact HTTP(S) origins that may host the iframe with the environment
variable or serve flag:

```sh
CLICKCLACK_EMBED_FRAME_ANCESTORS=https://control.example.com,https://ops.example.com
```

```sh
clickclack serve \
  --embed-frame-ancestors https://control.example.com,https://ops.example.com
```

The JSON config-file equivalent is:

```json
{
  "embed_frame_ancestors": [
    "https://control.example.com",
    "https://ops.example.com"
  ]
}
```

ClickClack validates each value as an origin without credentials, a path,
query, or fragment. The resulting policy always retains `'self'`. Other SPA,
API, upload, and asset responses keep their existing frame behavior.

## Cookie and deployment topology

An iframe is authenticated only when the browser sends the ClickClack session
cookie in that embedding context. ClickClack's cookie SameSite mode follows the
configured `CLICKCLACK_PUBLIC_URL` and `CLICKCLACK_PUBLIC_API_URL`: same-host
deployments use `SameSite=Lax`, while different HTTPS frontend/API hostnames
use `SameSite=None; Secure`. Browser third-party-cookie controls can still
block cookies in an unrelated-site iframe even when the cookie uses
`SameSite=None`. Allowing an unrelated origin in `frame-ancestors` does not
change this cookie setting; an embed on an unrelated site will not authenticate
when the session cookie is `SameSite=Lax`.

The recommended deployment keeps ClickClack and the host application under the
same parent domain, such as `chat.example.com` and `control.example.com`. That
topology is same-site, avoids depending on third-party-cookie exceptions, and
still allows each service to keep its own origin. Do not loosen CORS, cookie,
or global frame policy for embedding; configure only the host origins that need
the `/embed/*` view.

## OpenClaw ID and other cross-site hosts

Signing in with OpenClaw ID as an OIDC provider creates a normal ClickClack
session. It does not grant the OpenClaw ID browser access to that session in a
cross-site iframe. Framing permission and session-cookie delivery are separate
requirements:

1. Add the exact parent origin to `CLICKCLACK_EMBED_FRAME_ANCESTORS`. A successful
   HTTP response is not enough: the browser can still refuse to display it when
   the parent's origin is absent from `frame-ancestors`.
2. Use a same-site deployment for authenticated embeds, as described above.
   Cross-site embedded authentication is not guaranteed, even after allowing
   the parent origin or signing in to ClickClack in a separate tab.

Hosts should always provide an **Open in ClickClack** link outside the iframe,
pointing to the canonical channel or thread URL from the full app. For example:

```html
<a
  href="https://chat.example.com/app/T01KR3EXAMPLE1234/C01KR3EXAMPLE1234"
  target="_blank"
  rel="noopener noreferrer"
>
  Open in ClickClack
</a>
```

Copy the actual full-app URL for the discussion; do not use its `/embed/` URL
for this link. Keep the link visible even while the iframe loads. When framing
is blocked, ClickClack cannot render its own sign-in fallback inside the frame,
and a host's iframe `load` event is not proof that an authenticated discussion
is visible. The link lets users sign in and continue at the top level without
depending on third-party cookies or relaxing ClickClack's security policy.

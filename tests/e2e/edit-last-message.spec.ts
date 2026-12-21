import { expect, test, type Page } from "@playwright/test";
import type { Message } from "../../apps/web/src/lib/types";
import { waitForAppReady } from "./app-ready";
import { createGeneralChannel } from "./channel-fixture";
import { deferred, expectInsideThread, longThread } from "./thread-fixture";

type Surface = "channel" | "direct" | "thread" | "embedded channel" | "embedded thread";

async function fixture(page: Page, surface: Surface) {
  const { workspace, channel, route } = await createGeneralChannel(page, "Edit last message");
  const botResponse = await page.request.post(`/api/workspaces/${workspace.id}/bots`, {
    data: {
      display_name: "Another author",
      handle: `other-${channel.id.slice(-10).toLowerCase()}`,
      token_name: "e2e",
      scopes: ["bot:write"],
    },
  });
  expect(botResponse.ok()).toBe(true);
  const { bot, bot_token } = await botResponse.json();
  const otherHeaders = { Authorization: `Bearer ${bot_token.token}` };
  let endpoint = `/api/channels/${channel.id}/messages`;
  let href = route;
  const inThread = surface.includes("thread");
  if (surface === "direct") {
    const response = await page.request.post("/api/dms", {
      data: { workspace_id: workspace.id, member_ids: [bot.id] },
    });
    expect(response.ok()).toBe(true);
    const { conversation } = await response.json();
    endpoint = `/api/dms/${conversation.id}/messages`;
    href = `/app/${workspace.route_id}/${conversation.route_id}`;
  }
  const post = async (body: string, other = false) => {
    const response = await page.request.post(endpoint, {
      data: { body },
      ...(other ? { headers: otherHeaders } : {}),
    });
    expect(response.ok()).toBe(true);
    return (await response.json()).message as Message;
  };
  const first = await post("My earlier message");
  if (inThread) {
    const response = await page.request.get(`/api/messages/${first.id}/thread`);
    expect(response.ok()).toBe(true);
    const { root } = await response.json();
    endpoint = `/api/messages/${first.id}/thread/replies`;
    href =
      surface === "thread"
        ? `/app/${workspace.route_id}/${root.route_id}`
        : `/embed/thread/${workspace.route_id}/${root.route_id}`;
  } else if (surface === "embedded channel") {
    href = `/embed/channel/${workspace.route_id}/${channel.route_id}`;
  }
  const latest = await post("My latest typo");
  const deleted = await post("Deleted own message");
  expect((await page.request.delete(`/api/messages/${deleted.id}`)).ok()).toBe(true);
  await post("A newer message from somebody else", true);
  await page.goto(href);
  if (!surface.startsWith("embedded")) await waitForAppReady(page);
  const composer = page.getByLabel(inThread ? "Reply body" : "Message body", { exact: true });
  await expect(composer).toBeVisible();
  const row = page.locator(`[data-message-id="${latest.id}"]`).last();
  await expect(row.locator(".markdown")).toHaveText(latest.body);
  return { first, latest, row, composer, post, endpoint, href, channel };
}

for (const surface of [
  "channel",
  "direct",
  "thread",
  "embedded channel",
  "embedded thread",
] as const) {
  test(`Up edits the latest own message in a ${surface}`, async ({ page }) => {
    const { latest, row, composer } = await fixture(page, surface);
    await composer.press("ArrowUp");
    const editor = row.getByRole("textbox", { name: "Edit message", exact: true });
    await expect(editor).toBeFocused();
    await expect(editor).toHaveValue(latest.body);
    const corrected = "My latest typo corrected";
    await editor.fill(corrected);
    await composer.press("ArrowUp");
    await expect(editor).toHaveValue(corrected);
    await expect(editor).toBeFocused();
    await editor.press("Control+Enter");
    await expect(row.locator(".markdown")).toHaveText(corrected);
    await expect(composer).toBeFocused();
    const persisted = await page.request.get(`/api/messages/${latest.id}`);
    expect((await persisted.json()).message.body).toBe(corrected);

    await composer.press("ArrowUp");
    await editor.fill("Discard this correction");
    await editor.press("Escape");
    await expect(editor).toHaveCount(0);
    await expect(row.locator(".markdown")).toHaveText(corrected);
    await expect(composer).toBeFocused();
  });
}

test("Up leaves drafts, modifiers, IME, suggestions and composer widgets alone", async ({
  page,
}) => {
  const { row, composer } = await fixture(page, "channel");
  const editor = page.getByRole("textbox", { name: "Edit message", exact: true });
  for (const draft of ["Keep my draft", " ", "\n"]) {
    await composer.fill(draft);
    await composer.press("ArrowUp");
    await expect(composer).toHaveValue(draft);
    await expect(composer).toBeFocused();
    await expect(editor).toHaveCount(0);
  }
  await composer.fill("");
  for (const key of ["Shift+ArrowUp", "Control+ArrowUp", "Meta+ArrowUp", "Alt+ArrowUp"]) {
    await composer.press(key);
    await expect(composer).toBeFocused();
    await expect(editor).toHaveCount(0);
  }
  for (const composing of [{ isComposing: true }, { keyCode: 229 }]) {
    await composer.dispatchEvent("keydown", { key: "ArrowUp", ...composing });
    await expect(editor).toHaveCount(0);
  }

  await composer.fill("@other-");
  const suggestions = page.getByRole("listbox", { name: "Mention suggestions" });
  await expect(suggestions).toBeVisible();
  await composer.press("ArrowUp");
  await expect(suggestions).toBeVisible();
  await expect(editor).toHaveCount(0);
  await composer.fill("");

  await row.hover();
  await row.getByRole("button", { name: "Reply", exact: true }).click();
  await composer.press("ArrowUp");
  await expect(page.getByLabel("Replying to message")).toBeVisible();
  await expect(editor).toHaveCount(0);
  await composer.press("Escape");

  await page.getByLabel("Upload file").setInputFiles({
    name: "draft.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("An attachment draft"),
  });
  await expect(page.getByRole("button", { name: "Remove attachment" })).toBeVisible();
  await composer.press("ArrowUp");
  await expect(editor).toHaveCount(0);
  await page.getByRole("button", { name: "Remove attachment" }).click();

  await page.getByRole("button", { name: "GIF picker" }).click();
  await composer.press("ArrowUp");
  await expect(editor).toHaveCount(0);
});

test("Up reveals an existing edit without replacing its draft", async ({ page }) => {
  const { first, composer } = await fixture(page, "channel");
  const row = page.locator(`[data-message-id="${first.id}"]`);
  await row.hover();
  await row.getByRole("button", { name: "More actions" }).click();
  await row.getByRole("menuitem", { name: "Edit message" }).click();
  const editor = row.getByRole("textbox", { name: "Edit message", exact: true });
  await editor.fill("Retain the earlier edit");
  await composer.press("ArrowUp");
  await expect(editor).toHaveValue("Retain the earlier edit");
  await expect(editor).toBeFocused();
  await expect(page.getByRole("textbox", { name: "Edit message", exact: true })).toHaveCount(1);
  await editor.press("Escape");
  await expect(composer).toBeFocused();
});

test("Up reveals an own message outside the virtualized viewport", async ({ page }) => {
  const { latest, composer, post, href } = await fixture(page, "channel");
  for (let index = 0; index < 35; index++) await post(`Other message ${index}`, true);
  await page.goto(href);
  await waitForAppReady(page);
  await composer.press("ArrowUp");
  const editor = page
    .locator(`[data-message-id="${latest.id}"]`)
    .getByRole("textbox", { name: "Edit message", exact: true });
  await expect(editor).toBeVisible();
  await expect(editor).toBeFocused();
  await expect(editor).toHaveValue(latest.body);
});

test("Up skips pending and failed sends", async ({ page }) => {
  const { latest, row, composer, endpoint } = await fixture(page, "channel");
  const received = deferred();
  const release = deferred();
  await page.route(`**${endpoint}`, async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    received.resolve();
    await release.promise;
    await route.fulfill({ status: 503, json: { error: "Synthetic send failure" } });
  });
  try {
    await composer.fill("Unconfirmed message");
    await composer.press("Enter");
    await received.promise;
    await expect(page.locator(".message-row.is-pending")).toContainText("Unconfirmed message");
    await composer.press("ArrowUp");
    const editor = row.getByRole("textbox", { name: "Edit message", exact: true });
    await expect(editor).toHaveValue(latest.body);
    await editor.press("Escape");
    release.resolve();
    await expect(page.locator(".message-row.is-failed")).toContainText("Unconfirmed message");
    await composer.fill("");
    await composer.press("ArrowUp");
    await expect(editor).toHaveValue(latest.body);
  } finally {
    release.resolve();
  }
});

for (const surface of ["channel", "embedded channel"] as const) {
  test(`Up leaves an older ${surface} history window alone`, async ({ page }) => {
    const { composer, endpoint, href, post, row, latest } = await fixture(page, surface);
    await page.goto("about:blank");
    const newer = await post("Newer own message");
    const response = await page.request.get(`${endpoint}?before_seq=${newer.channel_seq}`);
    expect(response.ok()).toBe(true);
    const olderPage = await response.json();
    expect(olderPage.has_newer).toBe(true);
    await page.route(`**${endpoint}?*`, (route) => route.fulfill({ json: olderPage }));
    await page.goto(href);
    if (surface === "channel") await waitForAppReady(page);
    await expect(row.locator(".markdown")).toHaveText(latest.body);
    await expect(page.locator(`[data-message-id="${newer.id}"]`)).toHaveCount(0);
    await composer.press("ArrowUp");
    await expect(composer).toBeFocused();
    await expect(page.getByRole("textbox", { name: "Edit message", exact: true })).toHaveCount(0);
  });
}

for (const surface of ["thread", "embedded thread"] as const) {
  test(`Up keeps a live ${surface} following the latest reply`, async ({ page }) => {
    const { root, replies, workspace } = await longThread(page, 25);
    if (surface === "embedded thread") {
      await page.goto(`/embed/thread/${workspace.route_id}/${root.route_id}`);
    }
    const reply = (id: string) => page.locator(`.reply[data-message-id="${id}"]`);
    const latest = reply(replies.at(-1).id);
    await expectInsideThread(latest, page);
    const composer = page.getByLabel("Reply body", { exact: true });
    await composer.press("ArrowUp");
    const editor = latest.getByRole("textbox", { name: "Edit message", exact: true });
    await expect(editor).toBeFocused();
    await editor.press("Escape");
    await expect(composer).toBeFocused();
    const response = await page.request.post(`/api/messages/${root.id}/thread/replies`, {
      data: { body: "New arrival" },
    });
    expect(response.ok()).toBe(true);
    await expectInsideThread(reply((await response.json()).message.id), page);
    await expect(page.getByRole("button", { name: "Jump to latest" })).toHaveCount(0);
  });

  test(`Up leaves an older ${surface} history window alone`, async ({ page }) => {
    test.setTimeout(90_000);
    const { root, replies, workspace } = await longThread(page);
    const response = await page.request.post(`/api/messages/${root.id}/thread/replies`, {
      data: { body: "Newer own reply", quoted_message_id: replies[1].id },
    });
    expect(response.ok()).toBe(true);
    const { message } = await response.json();
    if (surface === "embedded thread") {
      await page.goto(`/embed/thread/${workspace.route_id}/${root.route_id}`);
    }
    const quote = page.locator(`.reply[data-message-id="${message.id}"]`);
    await quote.getByRole("button", { name: /Jump to quoted message/ }).click();
    await expectInsideThread(page.locator(`.reply[data-message-id="${replies[1].id}"]`), page);
    await expect(page.getByRole("button", { name: "Load newer replies" })).toBeVisible();
    const composer = page.getByLabel("Reply body", { exact: true });
    await composer.press("ArrowUp");
    await expect(composer).toBeFocused();
    await expect(page.getByRole("textbox", { name: "Edit message", exact: true })).toHaveCount(0);
  });
}

test("Up does nothing when there is no own message", async ({ page }) => {
  const { latest, first, composer, href } = await fixture(page, "channel");
  for (const id of [latest.id, first.id]) {
    expect((await page.request.delete(`/api/messages/${id}`)).ok()).toBe(true);
  }
  await page.goto(href);
  await waitForAppReady(page);
  await composer.press("ArrowUp");
  await expect(composer).toBeFocused();
  await expect(page.getByRole("textbox", { name: "Edit message", exact: true })).toHaveCount(0);
});

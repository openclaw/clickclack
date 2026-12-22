import { expect, test, type Page } from "@playwright/test";
import { createGeneralChannel } from "./channel-fixture";
import { deferred } from "./thread-fixture";
import { waitForAppReady } from "./app-ready";

async function fixture(page: Page) {
  const { workspace, channel, route } = await createGeneralChannel(page, "Design studio");
  const created = await page.request.post(`/api/workspaces/${workspace.id}/channels`, {
    data: { name: "launch-room" },
  });
  expect(created.ok()).toBe(true);
  const { channel: room } = await created.json();
  const response = await page.request.post(`/api/channels/${room.id}/messages`, {
    data: { body: "Launch checklist" },
  });
  expect(response.ok()).toBe(true);
  const { message } = await response.json();
  const reply = await page.request.post(`/api/messages/${message.id}/thread/replies`, {
    data: { body: "The launch is complete." },
  });
  expect(reply.ok()).toBe(true);
  const archived = await page.request.patch(`/api/channels/${room.id}`, {
    data: { archived: true },
  });
  expect(archived.ok()).toBe(true);
  const target = `/app/${workspace.route_id}/${room.route_id}`;
  return { workspace, channel, route, target, room, message };
}

async function openConnected(page: Page, path: string) {
  await page.goto(path);
  await waitForAppReady(page);
  await expect(page.locator('.shell[data-connected="true"]')).toBeVisible();
}

test("owner confirms the current archived channel and a connected thread retires", async ({
  page,
  context,
}, testInfo) => {
  const { channel, route, target, room, message } = await fixture(page);
  await page.request.post(`/api/channels/${channel.id}/messages`, {
    data: { body: "Welcome to the studio." },
  });
  const peer = await context.newPage();
  await openConnected(peer, target);
  const row = peer.locator(`.message-row[data-message-id="${message.id}"]`);
  await row.hover();
  await row.getByRole("button", { name: "Open thread", exact: true }).click();
  await expect(peer.getByText("The launch is complete.", { exact: true })).toBeVisible();
  await openConnected(page, target);
  const dialog = page.getByRole("dialog", { name: "Channel settings" });
  await page.getByRole("button", { name: "Channel settings", exact: true }).click();
  await dialog.getByRole("button", { name: "Delete channel" }).click();
  const remove = dialog.getByRole("button", { name: "Delete permanently" });
  await expect(remove).toBeDisabled();
  await dialog.getByLabel("Confirm channel ID").fill(room.id);
  await dialog.getByLabel("Confirm channel name").fill("wrong");
  await expect(remove).toBeDisabled();
  await dialog.getByLabel("Confirm channel name").fill(room.name);
  await expect(remove).toBeEnabled();
  await page.screenshot({ animations: "disabled", path: testInfo.outputPath("confirm.png") });
  const response = page.waitForResponse(
    (r) => r.request().method() === "DELETE" && r.url().endsWith("/" + room.id),
  );
  await remove.click();
  expect(await (await response).json()).toEqual({ deleted: true, cleanup_pending: false });
  for (const tab of [page, peer]) {
    await expect(tab).toHaveURL(route);
    await expect(tab.getByText("Welcome to the studio.", { exact: true })).toBeVisible();
    await expect(tab.locator('[aria-label="Thread pane"].open')).toHaveCount(0);
    await expect(tab.getByText("Launch checklist", { exact: true })).toHaveCount(0);
    await expect(tab.locator(`a[href$="/${room.route_id}"]`)).toHaveCount(0);
    await expect(tab.locator(".archived-channel-group")).toHaveCount(0);
  }
  await page.screenshot({ animations: "disabled", path: testInfo.outputPath("after.png") });
});

test("a purged cursor forces an authoritative refresh and a stale page cannot restore a channel", async ({
  page,
}) => {
  const { workspace, route, target, room } = await fixture(page);
  await openConnected(page, route);
  const composer = page.getByRole("textbox", { name: "Message body", exact: true });
  await composer.fill("Draft for general");
  const held = deferred();
  const release = deferred();
  const delivered = deferred();
  await page.route(
    `**/api/channels/${room.id}/messages?*`,
    async (handler) => {
      const response = await handler.fetch();
      held.resolve();
      await release.promise;
      await handler.fulfill({ response });
      delivered.resolve();
    },
    { times: 1 },
  );
  const archived = page.locator(".archived-channel-group");
  const link = page.locator(`a[href="${target}"]`);
  if (!(await link.isVisible())) await archived.getByRole("button").first().click();
  await link.click();
  await held.promise;
  try {
    const recovered = page.waitForResponse(
      (r) => r.url().includes("/api/realtime/events?") && r.url().includes("include_tail=true"),
    );
    const deletion = await page.request.delete(`/api/channels/${room.id}`, {
      data: { confirm_channel_id: room.id, confirm_name: room.name },
    });
    expect(deletion.ok()).toBe(true);
    await recovered;
    await expect(page).toHaveURL(route);
    await expect(page.locator('.shell[data-connected="true"]')).toBeVisible();
    await expect(archived).toHaveCount(0);
  } finally {
    release.resolve();
  }
  await delivered.promise;
  await expect(composer).toHaveValue("Draft for general");
  await expect(page).toHaveURL(route);
  await expect(page.getByText("Launch checklist", { exact: true })).toHaveCount(0);
  const channels = await page.request.get(`/api/workspaces/${workspace.id}/channels`);
  expect((await channels.json()).channels).toHaveLength(1);
});

test("embedded channel and thread retire on deletion", async ({ page, context }) => {
  const { workspace, channel, room, message } = await fixture(page);
  const thread = await context.newPage();
  const snapshot = await page.request.get(`/api/messages/${message.id}/thread`);
  const { root } = await snapshot.json();
  const marker = await page.request.post(`/api/channels/${channel.id}/messages`, {
    data: { body: "Ready" },
  });
  expect(marker.ok()).toBe(true);
  await page.goto(`/embed/channel/${workspace.route_id}/${room.route_id}`);
  await thread.goto(`/embed/thread/${workspace.route_id}/${root.route_id}`);
  await expect(page.getByText("Launch checklist", { exact: true })).toBeVisible();
  await expect(thread.getByText("The launch is complete.", { exact: true })).toBeVisible();
  const response = await page.request.delete(`/api/channels/${room.id}`, {
    data: { confirm_channel_id: room.id, confirm_name: room.name },
  });
  expect(response.ok()).toBe(true);
  await expect(page.getByRole("heading", { name: "Channel not found" })).toBeVisible();
  await expect(thread.getByRole("heading", { name: "Thread not found" })).toBeVisible();
  for (const tab of [page, thread])
    await expect(tab.getByText("Launch checklist", { exact: true })).toHaveCount(0);
});

test("retirement clears the channel draft and preserves a pending edit in another room", async ({
  page,
}) => {
  const { channel, room, route, target } = await fixture(page);
  const endpoint = `/api/channels/${room.id}`;
  expect((await page.request.patch(endpoint, { data: { archived: false } })).ok()).toBe(true);
  const posted = await page.request.post(`/api/channels/${channel.id}/messages`, {
    data: { body: "Draft review" },
  });
  expect(posted.ok()).toBe(true);
  await openConnected(page, route);
  const composer = page.getByRole("textbox", { name: "Message body", exact: true });
  await expect(page.getByText("Draft review", { exact: true })).toBeVisible();
  await composer.press("ArrowUp");
  const editor = page.getByRole("textbox", { name: "Edit message", exact: true });
  await editor.fill("Unfinished edit");
  await page.locator(`a[href="${target}"]`).click();
  await expect(page.getByText("Launch checklist", { exact: true })).toBeVisible();
  await composer.fill("Do not carry this draft to general");
  expect((await page.request.patch(endpoint, { data: { archived: true } })).ok()).toBe(true);
  await expect(composer).toBeDisabled();
  expect(
    (
      await page.request.delete(endpoint, {
        data: { confirm_channel_id: room.id, confirm_name: room.name },
      })
    ).ok(),
  ).toBe(true);
  await expect(page).toHaveURL(route);
  await expect(editor).toHaveValue("Unfinished edit");
  await expect(composer).toHaveValue("");
});

test("returning to a workspace drops drafts for channels deleted while away", async ({ page }) => {
  const { workspace, room, route, target } = await fixture(page);
  const elsewhere = await createGeneralChannel(page, "Other studio");
  const endpoint = `/api/channels/${room.id}`;
  expect((await page.request.patch(endpoint, { data: { archived: false } })).ok()).toBe(true);
  await openConnected(page, target);
  const composer = page.getByRole("textbox", { name: "Message body", exact: true });
  await composer.fill("Private launch draft");
  await page.locator(`a[href="/app/${elsewhere.workspace.route_id}"]`).click();
  await expect(page).toHaveURL(elsewhere.route);
  await expect(page.locator('.shell[data-connected="true"]')).toBeVisible();
  expect((await page.request.patch(endpoint, { data: { archived: true } })).ok()).toBe(true);
  expect(
    (
      await page.request.delete(endpoint, {
        data: { confirm_channel_id: room.id, confirm_name: room.name },
      })
    ).ok(),
  ).toBe(true);
  await page.locator(`a[href="/app/${workspace.route_id}"]`).click();
  await expect(page).toHaveURL(route);
  await expect(composer).toHaveValue("");
  await expect(page.getByText("Launch checklist", { exact: true })).toHaveCount(0);
});

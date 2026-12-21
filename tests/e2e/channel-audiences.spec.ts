import { expect, test } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { waitForAppReady } from "./app-ready";

test("audience revocation clears a connected channel and its thread", async ({ page }) => {
  const suffix = randomUUID().slice(0, 8);
  const workspaceResponse = await page.request.post("/api/workspaces", {
    data: { name: `Audience proof ${suffix}` },
  });
  expect(workspaceResponse.ok()).toBe(true);
  const { workspace } = await workspaceResponse.json();
  const channelResponse = await page.request.post(`/api/workspaces/${workspace.id}/channels`, {
    data: { name: `private-${suffix}` },
  });
  expect(channelResponse.ok()).toBe(true);
  const { channel } = await channelResponse.json();
  const fallbackResponse = await page.request.post(`/api/workspaces/${workspace.id}/channels`, {
    data: { name: `remaining-${suffix}` },
  });
  expect(fallbackResponse.ok()).toBe(true);
  const postResponse = await page.request.post(`/api/channels/${channel.id}/messages`, {
    data: { body: "Synthetic private discussion" },
  });
  expect(postResponse.ok()).toBe(true);
  const { message } = await postResponse.json();
  const replyResponse = await page.request.post(`/api/messages/${message.id}/thread/replies`, {
    data: { body: "Synthetic private reply" },
  });
  expect(replyResponse.ok()).toBe(true);
  await page.goto(`/app/${workspace.route_id}/${channel.route_id}`);
  await waitForAppReady(page);
  const row = page.locator(`.message-row[data-message-id="${message.id}"]`);
  await expect(row).toBeVisible();
  await row.hover();
  await row.getByRole("button", { name: "Open thread", exact: true }).click();
  await expect(page.getByText("Synthetic private reply", { exact: true })).toBeVisible();
  await page.screenshot({ path: "test-results/channel-audience-before.png" });

  expect(
    (
      await page.request.put(`/api/messages/${message.id}/followup`, {
        data: { scope: "message", marked: true },
      })
    ).ok(),
  ).toBe(true);
  await page.getByRole("button", { name: "Follow-ups", exact: true }).click();
  const inbox = page.getByRole("dialog", { name: "Personal follow-ups" });
  await expect(inbox).toBeVisible();
  await expect(inbox.getByText("Synthetic private discussion", { exact: true })).toBeVisible();

  const restricted = await page.request.put(`/api/channels/${channel.id}/audience`, {
    data: { restricted: true, member_user_ids: [] },
  });
  expect(restricted.ok()).toBe(true);
  await expect(inbox).not.toBeVisible();
  await expect(page.getByText("Synthetic private discussion", { exact: true })).toHaveCount(0);
  await expect(page.getByText("Synthetic private reply", { exact: true })).toHaveCount(0);
  await expect(page.locator(`a[href$="/${channel.route_id}"]`)).toHaveCount(0);
  await page.screenshot({ path: "test-results/channel-audience-after.png" });
  const hidden = await page.request.get(`/api/messages/${message.id}`);
  expect(hidden.status()).toBe(404);
  expect(await hidden.json()).toEqual({ error: "message not found" });
  await page.reload();
  await waitForAppReady(page);
  await expect(page.getByText("Synthetic private discussion", { exact: true })).toHaveCount(0);
});

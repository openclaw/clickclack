import { expect, test } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { waitForAppReady } from "./app-ready";

test("personal message and thread reminders survive reading and clear independently", async ({
  page,
}) => {
  const suffix = randomUUID().slice(0, 8);
  const workspaceResponse = await page.request.post("/api/workspaces", {
    data: { name: `Follow-ups ${suffix}` },
  });
  expect(workspaceResponse.ok()).toBe(true);
  const { workspace } = await workspaceResponse.json();
  const channelResponse = await page.request.post(`/api/workspaces/${workspace.id}/channels`, {
    data: { name: `followup-${suffix}` },
  });
  expect(channelResponse.ok()).toBe(true);
  const { channel } = await channelResponse.json();
  const response = await page.request.post(`/api/channels/${channel.id}/messages`, {
    data: { body: "Synthetic decision to follow up" },
  });
  expect(response.ok()).toBe(true);
  const { message } = await response.json();
  await page.goto(`/app/${workspace.route_id}/${channel.route_id}`);
  await waitForAppReady(page);
  const row = page.locator(`.message-row[data-message-id="${message.id}"]`);
  await expect(row).toBeVisible();
  await page.screenshot({ path: "test-results/followups-before.png" });
  await row.hover();
  await row.getByRole("button", { name: "More actions" }).click();
  await row.getByRole("menuitem", { name: "Follow up on message", exact: true }).click();
  await row.getByRole("menuitem", { name: "Follow up on thread", exact: true }).click();
  await expect(
    row.getByRole("menuitem", { name: "Thread saved for follow-up", exact: true }),
  ).toBeEnabled();
  await page.keyboard.press("Escape");
  await page.reload();
  await waitForAppReady(page);
  await page.getByRole("button", { name: "Follow-ups", exact: true }).click();
  const inbox = page.getByRole("dialog", { name: "Personal follow-ups" });
  await expect(inbox.getByText(message.body, { exact: true })).toHaveCount(2);
  await page.screenshot({ path: "test-results/followups-after.png" });
  await inbox.getByRole("button", { name: "Clear message follow-up", exact: true }).click();
  await expect(
    inbox.getByRole("button", { name: "Clear message follow-up", exact: true }),
  ).toHaveCount(0);
  await expect(
    inbox.getByRole("button", { name: "Clear thread follow-up", exact: true }),
  ).toBeVisible();
  await inbox.getByRole("button", { name: "Clear thread follow-up", exact: true }).click();
  await expect(inbox.getByText("No follow-ups saved.")).toBeVisible();
});

test("opening a saved reply loads it outside the latest thread page", async ({ page }) => {
  const suffix = randomUUID().slice(0, 8);
  const workspaceResponse = await page.request.post("/api/workspaces", {
    data: { name: `Reply follow-up ${suffix}` },
  });
  expect(workspaceResponse.ok()).toBe(true);
  const { workspace } = await workspaceResponse.json();
  const channelResponse = await page.request.post(`/api/workspaces/${workspace.id}/channels`, {
    data: { name: `reply-${suffix}` },
  });
  expect(channelResponse.ok()).toBe(true);
  const { channel } = await channelResponse.json();
  const rootResponse = await page.request.post(`/api/channels/${channel.id}/messages`, {
    data: { body: "Synthetic long discussion" },
  });
  expect(rootResponse.ok()).toBe(true);
  const { message: root } = await rootResponse.json();
  const replyResponse = await page.request.post(`/api/messages/${root.id}/thread/replies`, {
    data: { body: "The saved early reply" },
  });
  expect(replyResponse.ok()).toBe(true);
  const { message: reply } = await replyResponse.json();
  expect(
    (
      await page.request.put(`/api/messages/${reply.id}/followup`, {
        data: { scope: "message", marked: true },
      })
    ).ok(),
  ).toBe(true);
  for (let index = 0; index < 105; index++) {
    expect(
      (
        await page.request.post(`/api/messages/${root.id}/thread/replies`, {
          data: { body: `Later reply ${index}` },
        })
      ).ok(),
    ).toBe(true);
  }
  await page.goto(`/app/${workspace.route_id}/${channel.route_id}`);
  await waitForAppReady(page);
  await page.getByRole("button", { name: "Follow-ups", exact: true }).click();
  await page
    .getByRole("dialog", { name: "Personal follow-ups" })
    .getByRole("button", { name: /The saved early reply/ })
    .click();
  await expect(page.getByRole("dialog", { name: "Personal follow-ups" })).not.toBeVisible();
  await expect(page.locator(`.thread [data-message-id="${reply.id}"]`)).toBeVisible();
});

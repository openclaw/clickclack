import { expect, test } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { waitForAppReady } from "./app-ready";

type RGB = [number, number, number];

function parseColor(value: string): RGB {
  const color = value.trim();
  if (/^#[0-9a-f]{3}$/i.test(color)) {
    return [1, 2, 3].map((index) => Number.parseInt(`${color[index]}${color[index]}`, 16)) as RGB;
  }
  if (/^#[0-9a-f]{6}$/i.test(color)) {
    return [
      Number.parseInt(color.slice(1, 3), 16),
      Number.parseInt(color.slice(3, 5), 16),
      Number.parseInt(color.slice(5, 7), 16),
    ];
  }
  const rgb = color.match(/^rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)/i);
  if (!rgb) throw new Error(`unsupported color: ${value}`);
  return [Number(rgb[1]), Number(rgb[2]), Number(rgb[3])];
}

function relativeLuminance(color: RGB): number {
  const [red, green, blue] = color.map((channel) => {
    const value = channel / 255;
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

function contrastRatio(foreground: string, background: string): number {
  const values = [
    relativeLuminance(parseColor(foreground)),
    relativeLuminance(parseColor(background)),
  ];
  const lighter = Math.max(...values);
  const darker = Math.min(...values);
  return (lighter + 0.05) / (darker + 0.05);
}

for (const colorScheme of ["light", "dark"] as const) {
  test(`brand gradient text meets WCAG contrast in ${colorScheme} mode`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.goto("/app");
    const home = page.locator(".guild-rail .guild.home");
    await expect(home).toBeVisible();
    const readAppearance = () =>
      home.evaluate((element) => {
        const root = getComputedStyle(document.documentElement);
        const style = getComputedStyle(element);
        return {
          backgroundImage: style.backgroundImage,
          color: style.color,
          filter: style.filter,
          foreground: root.getPropertyValue("--brand-contrast"),
          firstStop: root.getPropertyValue("--brand-a"),
          secondStop: root.getPropertyValue("--brand-b"),
        };
      });
    type Appearance = Awaited<ReturnType<typeof readAppearance>>;
    let appearance: Appearance | undefined;
    await expect
      .poll(async () => {
        const candidate = await readAppearance();
        const ready = [
          candidate.backgroundImage,
          candidate.color,
          candidate.foreground,
          candidate.firstStop,
          candidate.secondStop,
        ].every((value) => value.trim().length > 0);
        if (ready) appearance = candidate;
        return ready;
      })
      .toBe(true);
    if (!appearance) throw new Error("brand appearance did not settle");

    expect(contrastRatio(appearance.foreground, appearance.firstStop)).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(appearance.foreground, appearance.secondStop)).toBeGreaterThanOrEqual(4.5);
    expect(parseColor(appearance.color)).toEqual(parseColor(appearance.foreground));

    let hoverAppearance: Appearance | undefined;
    await expect
      .poll(async () => {
        await home.hover();
        const candidate = await readAppearance();
        const ready =
          candidate.backgroundImage.trim().length > 0 && candidate.color.trim().length > 0;
        if (ready) hoverAppearance = candidate;
        return ready;
      })
      .toBe(true);
    if (!hoverAppearance) throw new Error("brand hover appearance did not settle");
    expect(hoverAppearance.backgroundImage).toBe(appearance.backgroundImage);
    expect(parseColor(hoverAppearance.color)).toEqual(parseColor(appearance.foreground));
    expect(hoverAppearance.filter).toBe("none");
  });
}

for (const colorScheme of ["light", "dark"] as const) {
  test(`pinned messages meet WCAG contrast in ${colorScheme} mode`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    const suffix = randomUUID().slice(0, 8);
    const workspaceResponse = await page.request.post("/api/workspaces", {
      data: { name: `Pin Contrast ${suffix}` },
    });
    expect(workspaceResponse.ok()).toBe(true);
    const { workspace } = await workspaceResponse.json();
    const channelResponse = await page.request.post(`/api/workspaces/${workspace.id}/channels`, {
      data: { name: `pin-contrast-${suffix}`, kind: "public" },
    });
    expect(channelResponse.ok()).toBe(true);
    const { channel } = await channelResponse.json();
    const body = "Release notes are due on Friday";
    const messageResponse = await page.request.post(`/api/channels/${channel.id}/messages`, {
      data: { body },
    });
    expect(messageResponse.ok()).toBe(true);
    const { message } = await messageResponse.json();
    const pinResponse = await page.request.post(`/api/channels/${channel.id}/pins`, {
      data: { message_id: message.id },
    });
    expect(pinResponse.ok()).toBe(true);
    await page.goto(`/app/${workspace.route_id}/${channel.route_id}`);
    await waitForAppReady(page);
    await page.getByRole("button", { name: "Pinned items" }).click();
    const panel = page.getByRole("complementary", { name: "Pinned messages pane" });
    const item = panel.locator(".pinned-panel__item");
    await expect(item.getByText(body)).toBeVisible();

    const background = await item.evaluate((element) => getComputedStyle(element).backgroundColor);
    for (const selector of [".pinned-item__author", ".pinned-item__time", ".pinned-item__body p"]) {
      const color = await item
        .locator(selector)
        .evaluate((element) => getComputedStyle(element).color);
      expect.soft(contrastRatio(color, background), selector).toBeGreaterThanOrEqual(4.5);
    }
  });
}

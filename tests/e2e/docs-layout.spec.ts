import { expect, test } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";

test("narrow docs keep the install button and the last table column reachable", async ({
  page,
}) => {
  execFileSync(process.execPath, ["scripts/build-docs-site.mjs"]);
  await page.route("https://**/*", (route) => route.fulfill({ contentType: "text/css", body: "" }));
  await page.setViewportSize({ width: 320, height: 640 });
  await page.setContent(readFileSync("dist/docs-site/index.html", "utf8"));
  await expect(page.locator(".home-install .copy")).toBeInViewport({ ratio: 1 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320);

  await page.goto("about:blank");
  await page.setViewportSize({ width: 390, height: 844 });
  await page.setContent(readFileSync("dist/docs-site/cli.html", "utf8"));
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
  const table = page.locator(".table-scroll").first();
  await expect(table).toHaveAttribute("tabindex", "0");
  await table.evaluate((el) => {
    el.scrollIntoView({ behavior: "instant", block: "start" });
    el.focus({ preventScroll: true });
  });
  await page.keyboard.press("ArrowRight");
  await expect.poll(() => table.evaluate((el) => el.scrollLeft)).toBeGreaterThan(0);
  await table.evaluate((el) => el.scrollTo({ left: el.scrollWidth, behavior: "instant" }));
  const lastHeader = table.getByRole("columnheader").last();
  await expect(lastHeader).toBeInViewport();
  const bounds = await table.boundingBox();
  const header = await lastHeader.boundingBox();
  expect(header!.x).toBeGreaterThanOrEqual(bounds!.x - 1);
  expect(header!.x + header!.width).toBeLessThanOrEqual(bounds!.x + bounds!.width + 1);

  await page.setViewportSize({ width: 1280, height: 720 });
  await expect(table).not.toHaveAttribute("tabindex", "0");
});

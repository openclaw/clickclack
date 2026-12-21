import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

test("nested guides link to other guides on the docs site and repository files on GitHub", (t) => {
  const root = mkdtempSync(join(tmpdir(), "clickclack-docs-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  mkdirSync(join(root, "docs/features"), { recursive: true });
  writeFileSync(join(root, "docs/README.md"), "# Home\n\n## Setup\n");
  writeFileSync(join(root, "docs/install.md"), "# Install\n");
  writeFileSync(join(root, "docs/quickstart.md"), "# Quickstart\n");
  writeFileSync(
    join(root, "docs/features/bots.md"),
    "# Bots\n\n[Setup](../README.md#setup) [Spec](../../SPEC.md#bots)\n",
  );
  const script = fileURLToPath(new URL("./build-docs-site.mjs", import.meta.url));
  const build = () => execFileSync(process.execPath, [script], { cwd: root });
  build();
  const page = join(root, "dist/docs-site/features/bots.html");
  const html = readFileSync(page, "utf8");
  assert.ok(html.includes('rel="canonical" href="bots.html"'));
  assert.ok(html.includes('href="../#setup">Setup</a>'));
  assert.ok(html.includes('href="https://github.com/openclaw/clickclack/blob/main/SPEC.md#bots">Spec</a>'));
  writeFileSync(join(root, "docs/CNAME"), "docs.example.test");
  build();
  assert.ok(readFileSync(page, "utf8").includes('rel="canonical" href="https://docs.example.test/features/bots.html"'));
});

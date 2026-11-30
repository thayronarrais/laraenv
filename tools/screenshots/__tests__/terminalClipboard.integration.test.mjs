import { afterAll, beforeAll, describe, expect, it } from "vitest";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";
import { startServer } from "../serve.mjs";
import { buildInitScript } from "../mock/base.mjs";
import { BASE_STATE, mergeState } from "../mock/state.mjs";

const here = path.dirname(fileURLToPath(import.meta.url));
let browser;
let server;
beforeAll(async () => {
  server = await startServer(path.resolve(here, "../../../desktop/frontend/dist"));
  browser = await chromium.launch({ headless: true });
}, 30_000);
afterAll(async () => { await browser?.close(); await server?.close(); });

async function openTerminalClipboard(context) {
  const state = mergeState(BASE_STATE, {
    webgl: false,
    workspace: {
      version: 2,
      groups: [{ x: 0, y: 0, w: 900, h: 600, snap: "max", activeTabIndex: 0, tabs: [
        { label: "Clipboard local", activeLeafIndex: 0, tree: { type: "leaf", label: "Clipboard local", kind: "powershell", spawn: { kind: "project", projectName: "clipboard-local", terminalKind: "powershell" } } },
        { label: "Clipboard SSH", activeLeafIndex: 0, tree: { type: "leaf", label: "Clipboard SSH", kind: "ssh", spawn: { kind: "ssh", sshHostName: "clipboard-host" } } },
      ] }],
    },
  });
  await context.addInitScript({ content: buildInitScript({ state }) + `
    localStorage.setItem("l4e:terminal:copyMode", "mouse");
    window.__terminalClipboard = { text: "one\\ntwo", reads: 0, writes: [], copies: [] };
    const baseApp = window.go.main.App;
    const startProjectPty = () => Promise.resolve("smoke-local");
    const actions = {
      StartPtyForProject: startProjectPty,
      StartPtyForProjectCommand: startProjectPty,
      StartPtyForSSH: () => Promise.resolve("smoke-ssh"),
      WritePty: (id, data) => { window.__terminalClipboard.writes.push({ id, data }); return Promise.resolve(); },
      ResizePty: () => Promise.resolve(),
      StopPty: () => Promise.resolve(),
      ReadClipboardText: () => { window.__terminalClipboard.reads++; return Promise.resolve(window.__terminalClipboard.text); },
      WriteClipboardText: (text) => { window.__terminalClipboard.copies.push(text); window.__terminalClipboard.text = text; return Promise.resolve(); },
    };
    window.go.main.App = new Proxy({}, { get: (_, name) => actions[name] || baseApp[name] });
    Object.defineProperty(navigator, "clipboard", { value: { readText: actions.ReadClipboardText, writeText: actions.WriteClipboardText }, configurable: true });
  ` });
  const page = await context.newPage();
  page.setDefaultTimeout(8_000);
  const errors = [];
  page.on("pageerror", (error) => errors.push(String(error)));
  await page.goto(`${server.url}/index.html`, { waitUntil: "domcontentloaded" });
  await page.getByRole("button", { name: "Terminal", exact: true }).click();
  await page.locator(".xterm:visible .xterm-rows").waitFor();
  return { page, errors };
}

async function emitTerminalOutput(page, id, chunks) {
  await page.evaluate(({ id, chunks }) => {
    for (const chunk of chunks) window.__harness.emit("term:data:" + id, chunk);
  }, { id, chunks });
}

describe("real xterm clipboard input", () => {
  it("copies with right-click and pastes exactly once into local and SSH panes", async () => {
    const context = await browser.newContext({ viewport: { width: 1334, height: 871 } });
    try {
      const { page, errors } = await openTerminalClipboard(context);
      await page.evaluate(() => window.__harness.emit("term:data:smoke-local", "\x1b[?2004hREADY_LOCAL\r\n"));
      const output = page.locator(".xterm:visible").getByText("READY_LOCAL", { exact: true });
      await output.waitFor({ state: "visible" });
      // xterm's link canvas overlays its DOM text; send real pointer input at
      // the rendered word rather than requiring the span itself to receive it.
      const box = await output.boundingBox();
      const x = box.x + box.width / 2;
      const y = box.y + box.height / 2;
      await page.mouse.dblclick(x, y);
      await page.mouse.click(x, y, { button: "right" });
      await page.waitForFunction(() => window.__terminalClipboard.copies.length === 1);
      expect(await page.evaluate(() => window.__terminalClipboard.copies)).toEqual(["READY_LOCAL"]);
      await page.evaluate(() => { window.__terminalClipboard.text = "one\ntwo"; });
      await page.locator(".xterm:visible .xterm-screen").click({ button: "right" });
      await page.waitForFunction(() => window.__terminalClipboard.writes.length === 1);
      await page.keyboard.press("Control+Shift+V");
      await page.waitForFunction(() => window.__terminalClipboard.writes.length === 2);

      await page.getByText("Clipboard SSH", { exact: true }).click();
      await page.waitForFunction(() => window.__harness.hasListener("term:data:smoke-ssh"));
      await page.locator(".xterm:visible .xterm-rows").waitFor();
      await page.evaluate(() => window.__harness.emit("term:data:smoke-ssh", "\x1b[?2004hREADY_SSH\r\n"));
      await page.locator(".xterm:visible").getByText("READY_SSH", { exact: true }).waitFor();
      await page.locator(".xterm:visible .xterm-screen").click({ button: "right" });
      await page.waitForFunction(() => window.__terminalClipboard.writes.length === 3);
      expect(await page.evaluate(() => window.__terminalClipboard.writes)).toEqual([
        { id: "smoke-local", data: "\x1b[200~one\rtwo\x1b[201~" },
        { id: "smoke-local", data: "\x1b[200~one\rtwo\x1b[201~" },
        { id: "smoke-ssh", data: "\x1b[200~one\rtwo\x1b[201~" },
      ]);
      expect(errors).toEqual([]);
      expect(await page.evaluate(() => window.__harness.missing)).toEqual([]);
    } finally { await context.close(); }
  }, 30_000);

  it("copies OSC 52 UTF-8 text from the focused pane and keeps clipboard queries private", async () => {
    const context = await browser.newContext({ viewport: { width: 1334, height: 871 } });
    try {
      const { page, errors } = await openTerminalClipboard(context);
      const textarea = page.locator(".xterm:visible .xterm-helper-textarea");
      await textarea.focus();
      expect(await textarea.evaluate(el => document.activeElement === el && document.hasFocus())).toBe(true);
      const local = "Olá, ação 🧪\nsegunda linha".padEnd(114, ".");
      const localBase64 = Buffer.from(local).toString("base64");
      await emitTerminalOutput(page, "smoke-local", [
        "\x1b", "]5", "2;c;", localBase64.slice(0, 3), localBase64.slice(3), "\x07", "LOCAL_OSC_DONE",
      ]);
      await page.locator(".xterm:visible").getByText("LOCAL_OSC_DONE", { exact: true }).waitFor();
      expect(await page.evaluate(() => window.__terminalClipboard.copies)).toEqual([local]);

      await page.getByText("Clipboard SSH", { exact: true }).click();
      await page.waitForFunction(() => window.__harness.hasListener("term:data:smoke-ssh"));
      await textarea.focus();
      expect(await textarea.evaluate(el => document.activeElement === el && document.hasFocus())).toBe(true);
      const ssh = "🧪 cópia SSH\nlinha 2";
      const sshBase64 = Buffer.from(ssh).toString("base64");
      await emitTerminalOutput(page, "smoke-ssh", [
        "\x1b]52;;", sshBase64.slice(0, 2), sshBase64.slice(2), "\x1b", "\\", "SSH_OSC_DONE",
      ]);
      await page.locator(".xterm:visible").getByText("SSH_OSC_DONE", { exact: true }).waitFor();
      expect(await page.evaluate(() => window.__terminalClipboard.copies)).toEqual([local, ssh]);

      // Each device-status request follows the OSC on the same stream. Its
      // response proves that xterm finished parsing even in the hidden tab.
      await emitTerminalOutput(page, "smoke-local", ["\x1b]52;c;aGlkZGVu\x07", "\x1b[5n"]);
      await page.waitForFunction(() => window.__terminalClipboard.writes.some(
        entry => entry.id === "smoke-local" && entry.data === "\x1b[0n",
      ));
      await emitTerminalOutput(page, "smoke-ssh", ["\x1b]52;c;?\x07", "\x1b[5n"]);
      await page.waitForFunction(() => window.__terminalClipboard.writes.some(
        entry => entry.id === "smoke-ssh" && entry.data === "\x1b[0n",
      ));
      await page.getByRole("button", { name: "Terminal", exact: true }).focus();
      expect(await textarea.evaluate(el => document.activeElement === el)).toBe(false);
      await emitTerminalOutput(page, "smoke-ssh", ["\x1b]52;c;Ymx1cnJlZA==\x07", "\x1b[5n"]);
      await page.waitForFunction(() => window.__terminalClipboard.writes.filter(
        entry => entry.id === "smoke-ssh" && entry.data === "\x1b[0n",
      ).length === 2);
      expect(await page.evaluate(() => window.__terminalClipboard)).toEqual({
        reads: 0, text: ssh, copies: [local, ssh],
        writes: [
          { id: "smoke-local", data: "\x1b[0n" },
          { id: "smoke-ssh", data: "\x1b[0n" },
          { id: "smoke-ssh", data: "\x1b[0n" },
        ],
      });
      expect(errors).toEqual([]);
      expect(await page.evaluate(() => window.__harness.missing)).toEqual([]);
    } finally { await context.close(); }
  }, 30_000);

  it.each([1002, 1003])("copies a Shift-drag selection and forwards plain right-clicks in mouse mode %i", async (mode) => {
    const context = await browser.newContext({ viewport: { width: 1334, height: 871 } });
    try {
      const { page, errors } = await openTerminalClipboard(context);
      await page.getByText("Clipboard SSH", { exact: true }).click();
      await page.waitForFunction(() => window.__harness.hasListener("term:data:smoke-ssh"));
      await page.locator(".xterm:visible .xterm-helper-textarea").focus();
      const word = "TUI_COPY_WORD";
      await emitTerminalOutput(page, "smoke-ssh", [
        "\x1b[?" + mode + "h\x1b[?1006h\r\n\r\nitem: \x1b[32m" + word + "\x1b[0m end\r\n",
      ]);
      const output = page.locator(".xterm:visible").getByText(word, { exact: true });
      await output.waitFor();
      const box = await output.boundingBox();
      const y = box.y + box.height / 2;
      await page.mouse.click(box.x + box.width / 2, y, { button: "right" });
      await page.waitForFunction(() => window.__terminalClipboard.writes.some(
        entry => entry.id === "smoke-ssh" && /^\x1b\[<2;\d+;\d+M$/.test(entry.data),
      ));

      await page.keyboard.down("Shift");
      await page.mouse.move(box.x + 1, y);
      await page.mouse.down();
      await page.mouse.move(box.x + box.width - 1, y, { steps: 6 });
      await page.mouse.up();
      await page.keyboard.up("Shift");
      await page.mouse.move(box.x + box.width + 14, y);
      await page.keyboard.press("Control+Shift+C");
      const clipboard = await page.evaluate(() => window.__terminalClipboard);
      expect(clipboard.copies).toEqual([word]);
      expect(clipboard.reads).toBe(0);
      // SGR reports for the right button and any-button-up hover are legitimate.
      // The left release that ends the native selection must stay local.
      expect(clipboard.writes.every(entry => /^\x1b\[<(2|35|39);\d+;\d+[Mm]$/.test(entry.data))).toBe(true);
      expect(errors).toEqual([]);
      expect(await page.evaluate(() => window.__harness.missing)).toEqual([]);
    } finally { await context.close(); }
  }, 30_000);
});

import { describe, expect, it, vi } from "vitest";
import { computeLauncher, type LauncherData } from "../launcher";

const data = (): LauncherData => ({
  projects: [{ name: "demo-shop", workspaceName: "Client A" }, { name: "acme" }],
  sshHosts: [],
  agentProviders: [
    { id: "claude", label: "Claude Code" },
    { id: "codex", label: "Codex" },
    { id: "kimi", label: "Kimi Code" },
  ],
  getProjectCommands: () => ({ artisan: [], npm: [] }),
  ensureProjectCommands: vi.fn(),
  runInTerminal: vi.fn(),
  openSSH: vi.fn(),
  launchAgent: vi.fn(),
  // Identity: this suite asserts on ids/labels built from data, not on
  // translated hint text, so resolving every key to itself keeps the
  // fixture readable while still exercising every d.t(...) call site.
  t: ((key: string) => key) as LauncherData["t"],
});

describe("command launcher agents", () => {
  it("turns project plus provider into a direct agent action", () => {
    const launcher = data();
    const state = computeLauncher("demo-shop codex", launcher);
    expect(state.mode).toBe("exclusive");
    expect(state.rows[0]).toMatchObject({ kind: "execute", label: "demo-shop · Client A + Codex", intent: { action: "launchAgent", project: "demo-shop", agentId: "codex" } });
    if (state.rows[0].kind === "execute") state.rows[0].run();
    expect(launcher.launchAgent).toHaveBeenCalledWith("demo-shop", "codex", "Codex");
  });

  it("uses the configured action for exact commands and keeps unrelated shell input runnable", () => {
    const launcher = data();
    const run = vi.fn();
    const intent = { action: "frameworkCommand" as const, project: "acme", commandId: "laravel:migrate:fresh" };
    launcher.framework = [{ id: "similar", label: "migrate:fresh --seed --force", hint: "php artisan migrate:fresh --seed --force", group: "acme", intent: { ...intent, commandId: "custom:other" }, run: vi.fn() }, { id: "fresh", label: "migrate:fresh --seed", hint: "php artisan migrate:fresh --seed", group: "acme", intent, run }];
    const full = computeLauncher("acme php artisan migrate:fresh --seed", launcher);
    expect(full.rows[0]).toMatchObject({ kind: "execute", intent });
    if (full.rows[0].kind === "execute") full.rows[0].run();
    expect(run).toHaveBeenCalledTimes(1);
    expect(computeLauncher("demo-shop ", launcher).rows.some(row => row.key === "fresh")).toBe(false);
    expect(computeLauncher("acme echo hello", launcher).rows[0]).toMatchObject({ key: "run" });
  });

  it("suggests providers from a partial provider name", () => {
    const state = computeLauncher("acme cl", data());
    expect(state.rows).toEqual([expect.objectContaining({ kind: "suggest", label: "Claude Code", complete: "acme claude" })]);
  });
});

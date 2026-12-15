// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { serializeWorkspace } from "../serialize";
import { group, leaf, tab, ws } from "./helpers";
import TerminalWorkspace from "../TerminalWorkspace";

const bridge = vi.hoisted(() => ({
  layout: "", listeners: new Map<string, (data: unknown) => void>(),
  upload: vi.fn(), download: vi.fn(), cancel: vi.fn(), stop: vi.fn(),
  listRemote: vi.fn(), listLocal: vi.fn(),
}));
vi.mock("../../../../wailsjs/go/main/App", () => ({
  ListTerminals: async () => ({ profiles: [], defaultKind: "", projectKinds: {} }),
  ListPhpVersions: async () => [], ListNodeVersions: async () => [], ListAgentSessions: async () => [],
  LoadTerminalWorkspace: async () => bridge.layout, SaveTerminalWorkspace: vi.fn(),
  StartPtyForSSH: async (host: string) => "term-" + host, StopPty: bridge.stop,
  SetFocusedAgentSession: vi.fn(), DrainTerminalAttach: async () => [],
  SFTPHomeLocal: async () => "C:\\work", SFTPOpen: async () => "/srv",
  SFTPListLocal: bridge.listLocal, SFTPListRemote: bridge.listRemote,
  SFTPUpload: bridge.upload, SFTPDownload: bridge.download, SFTPCancel: bridge.cancel,
}));
vi.mock("../../../../wailsjs/runtime", () => ({
  EventsOn: (name: string, callback: (data: unknown) => void) => {
    bridge.listeners.set(name, callback);
    return () => bridge.listeners.delete(name);
  },
  EventsOff: (name: string) => bridge.listeners.delete(name),
}));
vi.mock("../../Terminal", () => ({ default: () => null }));
vi.mock("../../SFTPFileEditorModal", () => ({ default: () => null }));
vi.mock("../../../lib/i18n", () => {
  const translate = (key: string, vars?: { host?: string }) => vars?.host ?? key;
  return { useT: () => translate, useI18n: () => ({}) };
});

let slot: HTMLElement;
const title = (key: string) => screen.getByTitle(key);
const indicator = () => within(slot).getByRole("button");
const progress = (opId: string, bytes: number, done = false, result?: { error: string; cancelled?: boolean }) => {
  const emit = bridge.listeners.get("sftp:progress:" + opId);
  expect(emit).toBeDefined();
  act(() => emit!({ opId, bytes, total: 100, current: "/srv/demo.zip", done, ...result }));
};

beforeEach(() => {
  vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
  vi.clearAllMocks();
  bridge.listeners.clear();
  const tabs = ["alpha", "beta"].map(host => tab(host, leaf(host, {
    kind: "ssh", spawn: { kind: "ssh", sshHostName: host },
  })));
  bridge.layout = JSON.stringify(serializeWorkspace(ws([group("remote", tabs)])));
  bridge.listLocal.mockResolvedValue([{ name: "demo.zip", path: "C:\\work\\demo.zip", size: 100 }]);
  bridge.listRemote.mockResolvedValue([{ name: "data.txt", path: "/srv/data.txt", size: 100 }]);
  bridge.cancel.mockResolvedValue(undefined);
  slot = document.createElement("div");
  document.body.appendChild(slot);
});

afterEach(() => {
  cleanup();
  slot.remove();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

async function openAndUpload() {
  fireEvent.click(await screen.findByTitle("terminal.group.sftpTooltip"));
  fireEvent.click(await screen.findByTitle("demo.zip"));
  fireEvent.click(title("ssh.sftp.uploadTooltip"));
  return bridge.upload.mock.lastCall![1] as string;
}

it("tracks two simultaneous uploads across pages and reopens the right session without re-dispatching", async () => {
  const view = render(<TerminalWorkspace active transferSlot={slot} />);
  const first = await openAndUpload();
  fireEvent.click(screen.getByText("ssh.sftp.transfers.background"));
  expect(document.querySelector(".modal-backdrop")).toBeNull();
  progress(first, 22);
  expect(indicator().textContent).toContain("22%");

  fireEvent.click(screen.getByText("beta"));
  const second = await openAndUpload();
  expect(bridge.upload.mock.calls).toEqual([
    ["term-alpha", first, "C:\\work\\demo.zip", "/srv/demo.zip"],
    ["term-beta", second, "C:\\work\\demo.zip", "/srv/demo.zip"],
  ]);
  expect(screen.getAllByRole("progressbar")).toHaveLength(1);
  fireEvent.click(title("common.close"));
  view.rerender(<TerminalWorkspace active={false} transferSlot={slot} />);
  progress(first, 47);
  progress(second, 12);
  fireEvent.click(indicator());
  const beta = screen.getByRole("button", { name: "beta" }).closest("li")!;
  expect(beta.textContent).toContain("12%");
  fireEvent.click(within(beta).getByText("ssh.sftp.cancelAction"));
  expect(bridge.cancel).toHaveBeenCalledWith(second);
  progress(second, 12, true, { error: "cancelled", cancelled: true });
  expect(screen.getByRole("status").textContent).toBe("ssh.sftp.transfers.cancelled");
  expect(screen.queryByRole("alert")).toBeNull();
  expect(bridge.listeners.has("sftp:progress:" + second)).toBe(false);
  fireEvent.click(screen.getByRole("button", { name: "alpha" }));
  await screen.findByTitle("demo.zip");
  expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe("47");
  expect(bridge.upload).toHaveBeenCalledTimes(2);
  bridge.listRemote.mockClear();
  progress(first, 100, true);
  await screen.findByText("ssh.sftp.transfers.completed");
  expect(bridge.listRemote.mock.calls).toEqual([["term-alpha", "/srv"]]);
  expect(bridge.listeners.has("sftp:progress:" + first)).toBe(false);
  expect(bridge.stop).not.toHaveBeenCalled();
  fireEvent.click(title("common.close"));
  fireEvent.click(indicator());
  fireEvent.click(screen.getByText("ssh.sftp.transfers.clearFinished"));
  expect(slot.childElementCount).toBe(0);
  view.rerender(<TerminalWorkspace active transferSlot={slot} />);
  await openAndUpload();
  expect(indicator().getAttribute("aria-expanded")).toBe("false");
  expect(screen.getAllByRole("progressbar")).toHaveLength(1);
});

it("keeps the host and failure details visible after the connection closes", async () => {
  vi.spyOn(window, "confirm").mockReturnValue(true);
  render(<TerminalWorkspace active transferSlot={slot} />);
  const op = await openAndUpload();
  fireEvent.click(title("common.close"));
  await act(async () => { fireEvent.click(title("terminal.group.closeGroupTooltip")); });
  expect(bridge.stop).toHaveBeenCalledWith("term-alpha");
  progress(op, 58, true, { error: "connection lost" });
  fireEvent.click(indicator());
  expect(screen.getByRole("alert").textContent).toBe("connection lost");
  expect(screen.getByText("alpha").closest("button")).toBeNull();
});

it("keeps downloads alive when hidden and refreshes only the current destination", async () => {
  render(<TerminalWorkspace active transferSlot={slot} />);
  const upload = await openAndUpload();
  fireEvent.click(await screen.findByTitle("data.txt"));
  fireEvent.click(title("ssh.sftp.downloadTooltip"));
  const download = bridge.download.mock.lastCall![1];
  fireEvent.click(title("common.close"));
  progress(download, 71);
  fireEvent.click(title("terminal.group.sftpTooltip"));
  await screen.findByTitle("data.txt");
  expect(screen.getByRole("progressbar", { name: "data.txt" }).getAttribute("aria-valuenow")).toBe("71");
  const remotePath = screen.getByDisplayValue("/srv");
  fireEvent.change(remotePath, { target: { value: "/other" } });
  fireEvent.keyDown(remotePath, { key: "Enter" });
  await act(async () => {});
  bridge.listLocal.mockClear();
  bridge.listRemote.mockClear();
  progress(upload, 100, true);
  progress(download, 100, true);
  await act(async () => {});
  expect(bridge.listLocal.mock.calls).toEqual([["C:\\work"]]);
  expect(bridge.listRemote).not.toHaveBeenCalled();
});

it("asks before disconnecting only an SSH session with an active transfer and cleans up on unmount", async () => {
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
  const view = render(<TerminalWorkspace active transferSlot={slot} />);
  const op = await openAndUpload();
  fireEvent.click(title("common.close"));
  const [alpha, beta] = screen.getAllByTitle("terminal.group.closeTabTooltip");
  await act(async () => { fireEvent.click(beta); });
  expect(confirm).not.toHaveBeenCalled();
  expect(bridge.stop).toHaveBeenCalledWith("term-beta");
  await act(async () => { fireEvent.click(alpha); });
  expect(confirm).toHaveBeenCalledWith("ssh.sftp.transfers.interruptTitle");
  expect(bridge.stop).not.toHaveBeenCalledWith("term-alpha");
  progress(op, 64);
  view.unmount();
  expect(bridge.listeners.has("sftp:progress:" + op)).toBe(false);
});

it("shows startup failures without leaving a live listener or a phantom upload", async () => {
  bridge.upload.mockRejectedValueOnce(new Error("offline"));
  render(<TerminalWorkspace active transferSlot={slot} />);
  const op = await openAndUpload();
  expect((await screen.findByRole("alert")).textContent).toBe("offline");
  expect(bridge.listeners.has("sftp:progress:" + op)).toBe(false);
  expect(screen.queryByRole("progressbar")).toBeNull();
  fireEvent.click(title("common.close"));
  expect(indicator().textContent).toContain("ssh.sftp.transfers.failed");
});

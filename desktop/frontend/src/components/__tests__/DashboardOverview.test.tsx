// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { DashboardActivity, DashboardHealth, useDashboardHealth } from "../DashboardOverview";
import PhpFpmStatus from "../PhpFpmStatus";
import ServiceLogsModal from "../ServiceLogsModal";
import { I18nProvider } from "../../lib/i18n";

const api = vi.hoisted(() => ({
  GetDashboardActivity: vi.fn(), GetDashboardHealth: vi.fn(), StartService: vi.fn(), ApplyDoctorFix: vi.fn(),
  ListLoggedServices: vi.fn(), ServiceStatus: vi.fn(), GetServiceLogs: vi.fn(), ListPhpFpmStatus: vi.fn(), StopService: vi.fn(),
  events: new Map<string, () => void>(),
}));
vi.mock("../PhpExtensionsModal", () => ({ default: () => null }));
vi.mock("../../../wailsjs/go/main/App", () => ({
  ...api, GetLanguage: async () => "en", GetLanguageOverrides: async () => null,
}));
vi.mock("../../../wailsjs/runtime", () => ({
  BrowserOpenURL: vi.fn(),
  EventsOn: (name: string, handler: () => void) => {
    api.events.set(name, handler);
    return () => { api.events.delete(name); };
  },
}));
beforeEach(() => {
  vi.resetAllMocks();
  api.events.clear();
});
afterEach(cleanup);

function HealthPanel({ visible = true }: { visible?: boolean }) {
  const health = useDashboardHealth(visible);
  return visible ? <DashboardHealth health={health} flash={vi.fn()} navigate={vi.fn()} /> : null;
}

function stopped(version: string) {
  return { id: "php:" + version, state: "problem", detail: version, action: "startService", target: "php-fpm:" + version };
}

it("ignores individual stops or all current stops without starting services, and can undo", async () => {
  api.GetDashboardHealth.mockResolvedValue({
    state: "problem", components: [stopped("5.6"), stopped("7.4"), stopped("8.1"), stopped("8.3"),
      { id: "php:8.4", state: "healthy", detail: "8.4" }],
  });
  const panel = (visible = true) => <I18nProvider><HealthPanel visible={visible} /></I18nProvider>;
  const { rerender } = render(panel());
  const trigger = await screen.findByRole("button", { name: "System health Problem" });
  fireEvent.click(trigger);
  const row = (version: string) => within(screen.getByText(version).closest("li")!);
  expect(row("8.4").queryByRole("button")).toBeNull();
  fireEvent.click(row("5.6").getByRole("button", { name: "Ignore" }));
  expect(row("5.6").getByText("Ignored")).toBeTruthy();
  expect(trigger.title).toBe("System health Problem");
  const bulk = screen.getByRole("button", { name: "Ignore all stopped services" });
  bulk.focus();
  fireEvent.click(bulk);
  expect(trigger.title).toBe("System health Healthy");
  expect(screen.getAllByText("Ignored")).toHaveLength(4);
  expect(document.activeElement).toBe(bulk);
  fireEvent.click(screen.getByRole("button", { name: "Restore ignored alerts" }));
  expect(screen.queryByText("Ignored")).toBeNull();
  expect(trigger.title).toBe("System health Problem");
  fireEvent.click(bulk);
  expect(api.StartService).not.toHaveBeenCalled();

  rerender(panel(false));
  rerender(panel());
  fireEvent.click(await screen.findByRole("button", { name: "System health Healthy" }));
  fireEvent.click(row("7.4").getByRole("button", { name: "Undo" }));
  expect(screen.getByRole("button", { name: "System health Problem" })).toBeTruthy();
  expect(row("7.4").getByText("Problem")).toBeTruthy();
  expect(row("8.1").getByText("Ignored")).toBeTruthy();
  fireEvent.click(row("8.1").getByRole("button", { name: "Start" }));
  expect(api.StartService).toHaveBeenCalledWith("php-fpm:8.1");
});

it("keeps other warnings and missing runtimes visible, and treats a new stop as a new alert", async () => {
  const pool = stopped("8.3");
  const warning = { id: "ports", state: "attention", detail: "" };
  api.GetDashboardHealth.mockResolvedValue({ state: "problem", components: [pool, warning] });
  render(<I18nProvider><HealthPanel /></I18nProvider>);
  const trigger = await screen.findByRole("button", { name: "System health Problem" });
  fireEvent.click(trigger);
  fireEvent.click(screen.getByRole("button", { name: "Ignore" }));
  expect(trigger.title).toBe("System health Attention");
  const refresh = () => fireEvent.click(screen.getByRole("button", { name: "Refresh health" }));
  api.GetDashboardHealth.mockResolvedValue({ state: "problem", components: [
    { ...pool, action: "openDownloads", target: "8.3.30" }, { id: "hosts:demo", state: "problem", detail: "demo.test", action: "repairHosts", target: "demo" },
  ] });
  refresh();
  await screen.findByRole("button", { name: "Open downloads" });
  expect(trigger.title).toBe("System health Problem");
  expect(screen.queryByRole("button", { name: "Ignore" })).toBeNull();
  api.GetDashboardHealth.mockResolvedValue({ state: "problem", components: [pool] });
  refresh();
  fireEvent.click(await screen.findByRole("button", { name: "Ignore" }));
  expect(trigger.title).toBe("System health Healthy");
  api.GetDashboardHealth.mockResolvedValue({ state: "healthy", components: [{ id: pool.id, state: "healthy", detail: "8.3" }] });
  refresh();
  await screen.findByText("Healthy");
  api.GetDashboardHealth.mockResolvedValue({ state: "problem", components: [pool] });
  refresh();
  await screen.findByRole("button", { name: "Ignore" });
  expect(trigger.title).toBe("System health Problem");
});

it("shows the failing component, starts its service, and refreshes the health dot", async () => {
  api.GetDashboardHealth.mockResolvedValueOnce({
    state: "attention", components: [{ id: "php:8.3", state: "attention", detail: "8.3", action: "startService", target: "php-fpm:8.3" }],
  }).mockResolvedValue({
    state: "healthy", components: [{ id: "php:8.3", state: "healthy", detail: "8.3" }],
  });
  render(<I18nProvider><HealthPanel /></I18nProvider>);
  const trigger = await screen.findByRole("button", { name: /System health Attention/i });
  expect(trigger.textContent).toBe("");
  expect(trigger.title).toBe("System health Attention");
  fireEvent.click(trigger);
  const details = screen.getByRole("dialog", { name: "System health" });
  expect(within(details).getByText("8.3")).toBeTruthy();
  fireEvent.click(within(details).getByRole("button", { name: "Start" }));
  expect(api.StartService).toHaveBeenCalledWith("php-fpm:8.3");
  await screen.findByRole("button", { name: /System health Healthy/i });
  expect(trigger.textContent).toBe("");
  expect(trigger.title).toBe("System health Healthy");
  expect(trigger.querySelector("svg")).toBeNull();
  expect(within(details).queryByRole("button", { name: "Start" })).toBeNull();
  fireEvent.keyDown(details, { key: "Escape" });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(trigger);
});

it("resumes alerts for a pool started and stopped from the PHP-FPM card while away", async () => {
  function DashboardWithPools({ visible }: { visible: boolean }) {
    const health = useDashboardHealth(visible);
    return <>
      {visible && <DashboardHealth health={health} flash={vi.fn()} navigate={vi.fn()} />}
      <PhpFpmStatus flash={vi.fn()} onChange={health.onPoolsChanged} />
    </>;
  }
  const view = (visible: boolean) => <I18nProvider><DashboardWithPools visible={visible} /></I18nProvider>;
  api.GetDashboardHealth.mockResolvedValue({ state: "problem", components: [stopped("8.3"), stopped("8.1")] });
  let status = "stopped";
  api.ListPhpFpmStatus.mockImplementation(async () => [{ version: "8.3", port: 9083, status }]);
  api.StartService.mockImplementation(async () => { status = "running"; });
  api.StopService.mockImplementation(async () => { status = "stopped"; });
  const { rerender } = render(view(true));
  fireEvent.click(await screen.findByRole("button", { name: "System health Problem" }));
  fireEvent.click(screen.getByRole("button", { name: "Ignore all stopped services" }));
  rerender(view(false));
  fireEvent.click(await screen.findByTitle("start"));
  fireEvent.click(await screen.findByTitle("stop"));
  await screen.findByTitle("start");
  expect(api.GetDashboardHealth).toHaveBeenCalledTimes(1);
  rerender(view(true));
  fireEvent.click(await screen.findByRole("button", { name: "System health Problem" }));
  expect(within(screen.getByText("8.3").closest("li")!).getByText("Problem")).toBeTruthy();
  expect(within(screen.getByText("8.1").closest("li")!).getByText("Ignored")).toBeTruthy();
});

it("loads activity only while open and restores focus on Escape", async () => {
  api.GetDashboardActivity.mockResolvedValue([]);
  render(<I18nProvider><DashboardActivity navigate={vi.fn()} /></I18nProvider>);
  const trigger = await screen.findByRole("button", { name: "Recent activity" });
  expect(trigger.getAttribute("aria-expanded")).toBe("false");
  expect(api.GetDashboardActivity).not.toHaveBeenCalled();
  fireEvent.click(trigger);
  const dialog = screen.getByRole("dialog", { name: "Recent activity" });
  await within(dialog).findByText("No activity yet.");
  expect(trigger.getAttribute("aria-expanded")).toBe("true");
  fireEvent.keyDown(dialog, { key: "Escape" });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(api.events.has("dashboard:activity")).toBe(false);
  expect(document.activeElement).toBe(trigger);

  fireEvent.click(trigger);
  await screen.findByText("No activity yet.");
  expect(api.GetDashboardActivity).toHaveBeenCalledTimes(2);
  fireEvent.pointerDown(document.body);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("retries an unavailable feed and opens the destination of a new worker event", async () => {
  api.GetDashboardActivity.mockRejectedValueOnce(new Error("offline")).mockResolvedValueOnce([])
    .mockResolvedValue([{ id: "1", kind: "worker-healed", page: "projects", target: "shop", detail: "cron", timestamp: "2026-10-12T10:00:00Z" }]);
  const navigate = vi.fn();
  render(<I18nProvider><DashboardActivity navigate={navigate} /></I18nProvider>);
  fireEvent.click(await screen.findByRole("button", { name: "Recent activity" }));
  await screen.findByText("Could not load recent activity.");
  fireEvent.click(screen.getByRole("button", { name: "Refresh activity" }));
  await screen.findByText("No activity yet.");
  act(() => api.events.get("dashboard:activity")!());
  fireEvent.click(await screen.findByRole("button", { name: /Cron job recovered for shop/ }));
  expect(navigate).toHaveBeenCalledWith("projects", "shop");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(api.events.has("dashboard:activity")).toBe(false);
});

it("selects the service from the feed even before this session has logs for it", async () => {
  api.ListLoggedServices.mockResolvedValue(["nginx"]);
  api.ServiceStatus.mockResolvedValue("stopped");
  api.GetServiceLogs.mockImplementation(async (name: string) => [name + " log output"]);
  render(<I18nProvider><ServiceLogsModal open initialService="mysql" onClose={vi.fn()} /></I18nProvider>);
  await screen.findByText("mysql log output");
  fireEvent.click(await screen.findByRole("button", { name: "Nginx" }));
  await screen.findByText("nginx log output");
  act(() => api.events.get("service:status")!());
  await waitFor(() => expect(api.ListLoggedServices).toHaveBeenCalledTimes(2));
  expect(screen.getByText("nginx log output")).toBeTruthy();
});

// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { DashboardActivity, DashboardHealth } from "../DashboardOverview";
import ServiceLogsModal from "../ServiceLogsModal";
import { I18nProvider } from "../../lib/i18n";

const api = vi.hoisted(() => ({
  GetDashboardActivity: vi.fn(), GetDashboardHealth: vi.fn(), StartService: vi.fn(), ApplyDoctorFix: vi.fn(),
  ListLoggedServices: vi.fn(), ServiceStatus: vi.fn(), GetServiceLogs: vi.fn(),
  events: new Map<string, () => void>(),
}));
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

it("shows the failing component, starts its service, and refreshes the health dot", async () => {
  api.GetDashboardHealth.mockResolvedValueOnce({
    state: "attention", components: [{ id: "php:8.3", state: "attention", detail: "8.3", action: "startService", target: "php-fpm:8.3" }],
  }).mockResolvedValue({
    state: "healthy", components: [{ id: "php:8.3", state: "healthy", detail: "8.3" }],
  });
  render(<I18nProvider><DashboardHealth flash={vi.fn()} navigate={vi.fn()} /></I18nProvider>);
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

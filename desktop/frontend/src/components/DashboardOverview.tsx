import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { ArrowUpRight, Bell, BellOff, History, RefreshCw, X } from "lucide-react";
import { ApplyDoctorFix, GetDashboardActivity, GetDashboardHealth, StartService } from "../../wailsjs/go/main/App";
import { BrowserOpenURL, EventsOn } from "../../wailsjs/runtime";
import { useI18n, useT } from "../lib/i18n";

type HealthComponent = {
  id: string; state: string; detail: string; action?: string; target?: string;
};
type Health = { state: string; components: HealthComponent[] };
type Activity = { id: string; kind: string; page: string; target: string; detail?: string; timestamp: string };
export type DashboardDestination = (page: string, target: string) => void;

const healthEvents = [
  "service:status", "stack:changed", "install:installed", "project:added", "project:removed",
  "project:paused-changed", "project:runtime-changed", "project:tld-changed", "dashboard:activity",
];
const activityEvents = ["dashboard:activity"];
const stateColors: Record<string, string> = {
  healthy: "bg-emerald-400", attention: "bg-amber-400", problem: "bg-red-400", ignored: "bg-zinc-500",
};
const healthLabels: Record<string, string> = {
  healthy: "dashboard.health.healthy", attention: "dashboard.health.attention", problem: "dashboard.health.problem",
  checking: "dashboard.health.checking", unavailable: "dashboard.health.unavailable", web: "dashboard.health.web",
  php: "dashboard.health.php", hosts: "dashboard.health.hosts", watcher: "dashboard.health.watcher",
  vcRuntime: "dashboard.health.vcRuntime", ports: "dashboard.health.ports", startService: "dashboard.health.startService",
  repairHosts: "dashboard.health.repairHosts", installRuntime: "dashboard.health.installRuntime",
  openDownloads: "dashboard.health.openDownloads", ignored: "dashboard.health.ignored",
};

// Coalesce bursts such as Start All. If an event arrives during a read,
// fetch once more after it finishes so a slow older snapshot never wins.
function useDashboardSnapshot<T>(read: () => Promise<T>, events: string[], { poll = false, enabled = true } = {}) {
  const [value, setValue] = useState<T | null>(null);
  const [failed, setFailed] = useState(false);
  const refreshRef = useRef<() => void>(() => {});
  const refresh = useCallback(() => refreshRef.current(), []);
  useEffect(() => {
    if (!enabled) return;
    let active = true;
    let busy = false;
    let pending = false;
    let timer: number | undefined;
    async function load() {
      if (document.hidden) return;
      if (busy) { pending = true; return; }
      busy = true;
      try {
        const next = await read();
        if (active) { setValue(next); setFailed(false); }
      } catch {
        if (active) setFailed(true);
      } finally {
        busy = false;
        if (active && pending) { pending = false; void load(); }
      }
    }
    const schedule = () => {
      if (timer !== undefined) return;
      timer = window.setTimeout(() => { timer = undefined; void load(); }, 200);
    };
    const off = events.map(name => EventsOn(name, schedule));
    const interval = poll ? window.setInterval(schedule, 60000) : undefined;
    window.addEventListener("focus", schedule);
    document.addEventListener("visibilitychange", schedule);
    refreshRef.current = load;
    void load();
    return () => {
      active = false;
      refreshRef.current = () => {};
      window.removeEventListener("focus", schedule);
      document.removeEventListener("visibilitychange", schedule);
      window.clearInterval(interval);
      window.clearTimeout(timer);
      off.forEach(cancel => cancel());
    };
  }, [read, events, poll, enabled]);
  return { value, failed, refresh };
}

function DashboardPopover({ id, label, button, buttonClassName, align = "right", children }: {
  id: string; label: string; button: ReactNode; buttonClassName: string; align?: "left" | "right";
  children: (close: () => void) => ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const container = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const close = () => { setOpen(false); trigger.current?.focus(); };
  useEffect(() => {
    if (!open) return;
    const outside = (e: PointerEvent) => {
      if (!container.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", outside);
    return () => document.removeEventListener("pointerdown", outside);
  }, [open]);

  return <div ref={container} className="relative flex shrink-0 [--wails-draggable:no-drag]" onKeyDown={event => {
    if (event.key === "Escape" && open) { event.stopPropagation(); close(); }
  }} onBlur={event => {
    if (event.relatedTarget && !event.currentTarget.contains(event.relatedTarget)) setOpen(false);
  }}>
    <button ref={trigger} type="button" aria-expanded={open} aria-haspopup="dialog"
      aria-label={label} title={label} aria-controls={open ? id : undefined}
      onClick={() => setOpen(!open)} className={buttonClassName}>
      {button}
    </button>
    {open && <section id={id} role="dialog" aria-labelledby={id + "-title"}
      className={"glass-strong absolute top-full z-30 mt-2 max-h-[70vh] w-[min(25rem,65vw)] overflow-auto bg-[var(--c-bg-1)] p-3 shadow-xl " +
        (align === "left" ? "left-0" : "right-0")}>
      {children(close)}
    </section>}
  </div>;
}

function PopoverHeader({ id, title, refreshLabel, refresh, close }: {
  id: string; title: string; refreshLabel: string; refresh: () => void; close: () => void;
}) {
  const t = useT();
  return <header className="mb-2 flex items-center gap-2">
    <h2 id={id + "-title"} className="mr-auto text-sm font-semibold">{title}</h2>
    <button type="button" aria-label={refreshLabel} onClick={refresh} className="rounded p-1.5 hover:bg-white/10"><RefreshCw className="h-4 w-4" /></button>
    <button type="button" autoFocus aria-label={t("common.closeTooltip")} onClick={close} className="rounded p-1.5 hover:bg-white/10"><X className="h-4 w-4" /></button>
  </header>;
}

// Only an installed, stopped service has a start action. Missing binaries,
// port conflicts and other problems must never inherit an ignored stop.
function stoppedService(component: HealthComponent) {
  return component.action === "startService" ? component.target : undefined;
}

// Keep the choice on the mounted Dashboard when its title bar is removed
// during navigation. Each exception lasts for the current stop only.
export function useDashboardHealth(enabled: boolean) {
  const { value, failed, refresh } = useDashboardSnapshot<Health>(GetDashboardHealth, healthEvents, { poll: true, enabled });
  const [ignored, setIgnored] = useState<string[]>([]);
  const resume = useCallback((targets: string[]) => {
    setIgnored(prev => prev.some(name => targets.includes(name)) ? prev.filter(name => !targets.includes(name)) : prev);
  }, []);

  const stopped = (value?.components ?? []).map(stoppedService).filter((target): target is string => !!target);
  const current = ignored.filter(name => stopped.includes(name));
  if (current.length !== ignored.length) setIgnored(current);

  const onPoolsChanged = useCallback((running: string[]) => {
    resume(running);
    refresh();
  }, [resume, refresh]);
  return { value, failed, refresh, ignored: current, setIgnored, stopped, resume, onPoolsChanged };
}

export function DashboardHealth({ flash, navigate, health }: {
  flash: (message: string) => void; navigate: DashboardDestination; health: ReturnType<typeof useDashboardHealth>;
}) {
  const t = useT();
  const { value, failed, refresh, ignored, setIgnored, stopped, resume } = health;
  const [busy, setBusy] = useState<string | null>(null);

  const act = async (component: HealthComponent) => {
    if (busy) return;
    setBusy(component.id);
    const target = component.target ?? "";
    try {
      switch (component.action) {
        case "startService": resume([target]); await StartService(target); break;
        case "repairHosts": {
          const result = await ApplyDoctorFix({
            project: target, fixID: "hosts", confirmed: false, operationID: crypto.randomUUID(),
          });
          if (!result.success) flash(t("projects.doctor.fixFailed", { code: result.exitCode }));
          break;
        }
        case "installRuntime": BrowserOpenURL(target); break;
        case "openDownloads": navigate(component.id.startsWith("php") ? "php" : "downloads", target); break;
      }
    } catch (e) {
      flash(t("dashboard.errors.generic", { message: String(e) }));
    } finally { setBusy(null); refresh(); }
  };
  const allIgnored = ignored.length === stopped.length;
  const rows = (value?.components ?? []).map(component => {
    const target = stoppedService(component);
    const state = target && ignored.includes(target) ? "ignored" : component.state;
    return { component, target, state };
  });
  let state = failed ? "unavailable" : value?.state ?? "checking";
  if (!failed && ignored.length) {
    state = rows.some(row => row.state === "problem") ? "problem" :
      rows.some(row => row.state === "attention") ? "attention" : "healthy";
  }
  return <DashboardPopover id="dashboard-health" align="left" label={[t("dashboard.health.title"), t(healthLabels[state])].join(" ")}
    buttonClassName="inline-flex h-7 w-7 items-center justify-center rounded-full transition-colors hover:bg-white/10 aria-expanded:bg-white/10"
    button={<span aria-hidden="true" className={"h-2.5 w-2.5 rounded-full " + (stateColors[state] ?? "bg-zinc-400")} />}>
    {close => <>
      <PopoverHeader id="dashboard-health" title={t("dashboard.health.title")}
        refreshLabel={t("dashboard.health.refresh")} refresh={refresh} close={close} />
      {failed || !value ? <p role="status" className="text-xs opacity-70">{t(healthLabels[state])}</p> :
        <>
          {stopped.length > 1 &&
            <button type="button" disabled={busy !== null} onClick={() => setIgnored(allIgnored ? [] : stopped)}
              title={allIgnored ? undefined : t("dashboard.health.ignoreHint")}
              className="mb-1 flex w-full items-center gap-2 rounded-md bg-white/5 px-2 py-1.5 text-xs text-white/80 hover:bg-white/10 disabled:opacity-50">
              {allIgnored ? <Bell aria-hidden="true" className="h-3.5 w-3.5" /> : <BellOff aria-hidden="true" className="h-3.5 w-3.5" />}
              {t(allIgnored ? "dashboard.health.restoreAll" : "dashboard.health.ignoreAll")}
            </button>}
          <ul className="divide-y divide-white/10">
            {rows.map(({ component, target, state }) => {
              const label = t(healthLabels[component.id.split(":")[0]]);
              const inline = component.id === "web" || (component.id.startsWith("php:") && !component.id.startsWith("php:project:"));
              const description = "dashboard-health-" + component.id;
              return <li key={component.id} className="flex items-center gap-2 py-1.5">
                <span className={"h-2 w-2 shrink-0 rounded-full " + stateColors[state]} />
                <div id={description} className="min-w-0 flex-1 text-xs">
                  <div className="flex flex-wrap items-baseline gap-x-2">
                    <span className="font-medium">{label}{inline && component.detail && <span className="ml-1">{component.detail}</span>}</span>
                    <span className="text-white/60">{t(healthLabels[state])}</span>
                  </div>
                  {!inline && component.detail && <div className="mt-0.5 break-words text-white/65">{component.detail}</div>}
                </div>
                {target && <button type="button" disabled={busy !== null} aria-describedby={description}
                  title={state === "ignored" ? undefined : t("dashboard.health.ignoreHint")}
                  onClick={() => state === "ignored" ? resume([target]) : setIgnored([...ignored, target])}
                  className="shrink-0 rounded-md px-2 py-1 text-xs text-white/65 hover:bg-white/10 hover:text-white disabled:opacity-50">
                  {t(state === "ignored" ? "dashboard.health.undo" : "dashboard.health.ignore")}
                </button>}
                {component.action && <button type="button" aria-describedby={description} onClick={() => void act(component)} disabled={busy !== null}
                  className="shrink-0 rounded-md border border-white/15 px-2 py-1 text-xs hover:bg-white/10 disabled:opacity-50">
                  {t(healthLabels[component.action])}
                </button>}
              </li>;
            })}
          </ul>
        </>}
    </>}
  </DashboardPopover>;
}

const activityLabels: Record<string, string> = {
  "project-created": "dashboard.activity.projectCreated", "vhost-regenerated": "dashboard.activity.vhostRegenerated",
  "service-started": "dashboard.activity.serviceStarted", "service-stopped": "dashboard.activity.serviceStopped",
  "worker-failed": "dashboard.activity.workerFailed", "worker-healed": "dashboard.activity.workerHealed",
  "update-installed": "dashboard.activity.updateInstalled",
};
const workerLabels: Record<string, string> = {
  dev: "dashboard.activity.devWorker", queue: "dashboard.activity.queueWorker", cron: "dashboard.activity.cronWorker",
};

export function DashboardActivity({ navigate }: { navigate: DashboardDestination }) {
  const t = useT();
  return <DashboardPopover id="dashboard-activity" label={t("dashboard.activity.title")}
    buttonClassName="titlebar-action"
    button={<><History aria-hidden="true" className="h-4 w-4" /><span>{t("dashboard.activity.title")}</span></>}>
    {close => <ActivityList navigate={navigate} close={close} />}
  </DashboardPopover>;
}

function ActivityList({ navigate, close }: { navigate: DashboardDestination; close: () => void }) {
  const { t, formatDate } = useI18n();
  const { value, failed, refresh } = useDashboardSnapshot<Activity[]>(GetDashboardActivity, activityEvents);
  return <>
    <PopoverHeader id="dashboard-activity" title={t("dashboard.activity.title")}
      refreshLabel={t("dashboard.activity.refresh")} refresh={refresh} close={close} />
    {failed && <p role="alert" className="text-xs text-amber-300">{t("dashboard.activity.loadFailed")}</p>}
    {!value?.length ? !failed && <p role="status" className="text-xs opacity-60">{t(value ? "dashboard.activity.empty" : "dashboard.metrics.loading")}</p> :
      <ol className="max-h-[50vh] overflow-y-auto divide-y divide-white/10">
        {value.map(entry => {
          const label = entry.kind === "php-switched"
            ? entry.page === "projects" ? "dashboard.activity.phpProject" : "dashboard.activity.phpGlobal"
            : activityLabels[entry.kind];
          const date = new Date(entry.timestamp);
          if (!label || Number.isNaN(date.getTime())) return null;
          const worker = workerLabels[entry.detail ?? ""];
          return <li key={entry.id}>
            <button type="button" onClick={() => { close(); navigate(entry.page, entry.target); }}
              className="flex w-full items-center gap-2 rounded px-1 py-2 text-left text-xs hover:bg-white/5">
              <span className="min-w-0 flex-1 break-words">{t(label, { target: entry.target, version: entry.detail ?? "",
                worker: worker ? t(worker) : "" })}</span>
              <time dateTime={entry.timestamp} className="shrink-0 text-[10px] text-white/55">{formatDate(date, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" })}</time>
              <ArrowUpRight aria-hidden="true" className="h-3 w-3 shrink-0 text-white/50" />
            </button>
          </li>;
        })}
      </ol>}
  </>;
}

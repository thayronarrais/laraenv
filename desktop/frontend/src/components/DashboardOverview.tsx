import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { ArrowUpRight, History, RefreshCw, X } from "lucide-react";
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
  healthy: "bg-emerald-400", attention: "bg-amber-400", problem: "bg-red-400",
};
const healthLabels: Record<string, string> = {
  healthy: "dashboard.health.healthy", attention: "dashboard.health.attention", problem: "dashboard.health.problem",
  checking: "dashboard.health.checking", unavailable: "dashboard.health.unavailable", web: "dashboard.health.web",
  php: "dashboard.health.php", hosts: "dashboard.health.hosts", watcher: "dashboard.health.watcher",
  vcRuntime: "dashboard.health.vcRuntime", ports: "dashboard.health.ports", startService: "dashboard.health.startService",
  repairHosts: "dashboard.health.repairHosts", installRuntime: "dashboard.health.installRuntime",
  openDownloads: "dashboard.health.openDownloads",
};

// Coalesce bursts such as Start All. If an event arrives during a read,
// fetch once more after it finishes so a slow older snapshot never wins.
function useDashboardSnapshot<T>(read: () => Promise<T>, events: string[], poll = false) {
  const [value, setValue] = useState<T | null>(null);
  const [failed, setFailed] = useState(false);
  const refreshRef = useRef<() => void>(() => {});
  const refresh = useCallback(() => refreshRef.current(), []);
  useEffect(() => {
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
  }, [read, events, poll]);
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

export function DashboardHealth({ flash, navigate }: {
  flash: (message: string) => void; navigate: DashboardDestination;
}) {
  const t = useT();
  const { value, failed, refresh } = useDashboardSnapshot<Health>(GetDashboardHealth, healthEvents, true);
  const [busy, setBusy] = useState<string | null>(null);

  const act = async (component: HealthComponent) => {
    if (busy) return;
    setBusy(component.id);
    const target = component.target ?? "";
    try {
      switch (component.action) {
        case "startService": await StartService(target); break;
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
  const state = failed ? "unavailable" : value?.state ?? "checking";
  return <DashboardPopover id="dashboard-health" align="left" label={[t("dashboard.health.title"), t(healthLabels[state])].join(" ")}
    buttonClassName="inline-flex h-7 w-7 items-center justify-center rounded-full transition-colors hover:bg-white/10 aria-expanded:bg-white/10"
    button={<span aria-hidden="true" className={"h-2.5 w-2.5 rounded-full " + (stateColors[state] ?? "bg-zinc-400")} />}>
    {close => <>
      <PopoverHeader id="dashboard-health" title={t("dashboard.health.title")}
        refreshLabel={t("dashboard.health.refresh")} refresh={refresh} close={close} />
      {failed || !value ? <p role="status" className="text-xs opacity-70">{t(healthLabels[state])}</p> :
        <ul className="divide-y divide-white/10">
          {value.components.map(component => <li key={component.id} className="flex items-center gap-2 py-2">
            <span className={"h-2 w-2 shrink-0 rounded-full " + stateColors[component.state]} />
            <div className="min-w-0 flex-1 text-xs">
              <span className="font-medium">{t(healthLabels[component.id.split(":")[0]])}</span>
              <span className="ml-2 text-white/60">{t(healthLabels[component.state])}</span>
              {component.detail && <div className="mt-0.5 break-words text-white/65">{component.detail}</div>}
            </div>
            {component.action && <button type="button" onClick={() => void act(component)} disabled={busy !== null}
              className="shrink-0 rounded-md border border-white/15 px-2 py-1 text-xs hover:bg-white/10 disabled:opacity-50">
              {t(healthLabels[component.action])}
            </button>}
          </li>)}
        </ul>}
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

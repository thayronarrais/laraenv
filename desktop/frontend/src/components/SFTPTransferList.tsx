import { useEffect, useRef, useState, useSyncExternalStore, type CSSProperties } from "react";
import { AlertTriangle, ArrowDownUp, Ban, Check, ChevronDown, FolderOpen, Minus, X } from "lucide-react";
import { useT } from "../lib/i18n";
import PortalMenu from "./PortalMenu";
import type { SFTPTransfers, Transfer } from "./sftpTransfers";

export function formatSize(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

function percentage(item: Transfer) {
  return item.total > 0 ? Math.min(99, Math.floor(100 * item.bytes / item.total)) : undefined;
}

type OpenHost = (item: Transfer) => void;

function statusKey(item: Transfer) {
  if (item.cancelled) return "ssh.sftp.transfers.cancelled";
  return item.error ? "ssh.sftp.transfers.failed" : "ssh.sftp.transfers.completed";
}

function TransferRow({ item, transfers, onOpen }: {
  item: Transfer;
  transfers: SFTPTransfers;
  onOpen?: OpenHost | null;
}) {
  const t = useT();
  const [cancelError, setCancelError] = useState("");
  const pct = percentage(item);
  const current = item.current.split(/[\\/]/).pop();
  const openLabel = t("ssh.sftp.transfers.openHost", { host: item.hostLabel });
  const error = item.done ? !item.cancelled && item.error : cancelError;
  const StatusIcon = item.cancelled ? Ban : item.error ? AlertTriangle : Check;
  const statusColor = item.cancelled ? "text-white/70" : item.error ? "text-red-300" : "text-emerald-300";
  return (
    <li className="min-w-0 py-2 text-[11px]">
      <div className="flex items-center gap-2">
        {onOpen === null && <span className="max-w-[42%] truncate opacity-70" title={item.hostLabel}>{item.hostLabel}</span>}
        {onOpen && (
          <button type="button" className="flex max-w-[42%] items-center gap-1 text-accent2 hover:underline"
            title={openLabel} aria-label={openLabel} onClick={() => onOpen(item)}>
            <FolderOpen className="h-3.5 w-3.5 shrink-0" />
            <span className="truncate">{item.hostLabel}</span>
          </button>
        )}
        <span className="flex-1 truncate font-mono" title={item.destination}>
          {item.label}
          {current && current !== item.label && <span className="opacity-60"> · {current}</span>}
        </span>
        {item.done ? (
          <button type="button" className="rounded p-1 opacity-70 hover:bg-white/10 hover:opacity-100"
            title={t("ssh.sftp.transfers.dismissTooltip")} onClick={() => transfers.dismiss(item.opId)}>
            <X className="h-3 w-3" />
          </button>
        ) : (
          <button type="button" className="rounded bg-white/5 px-2 py-0.5 hover:bg-white/10"
            onClick={() => { setCancelError(""); transfers.cancel(item.opId).catch(e => setCancelError(String(e))); }}>
            {t("ssh.sftp.cancelAction")}
          </button>
        )}
      </div>
      <div className="mt-1 flex items-center gap-2 tabular-nums">
        <span className="opacity-70">{item.direction === "upload" ? t("ssh.sftp.transfers.uploadLabel") : t("ssh.sftp.transfers.downloadLabel")}</span>
        <span className="opacity-80">{formatSize(item.bytes)}{item.total > 0 && ` / ${formatSize(item.total)}`}</span>
        {item.done ? (
          <span role="status" className={`ml-auto flex items-center gap-1 ${statusColor}`}>
            <StatusIcon className="h-3 w-3" />
            {t(statusKey(item))}
          </span>
        ) : (
          <>
            <div role="progressbar" aria-label={item.label} aria-valuenow={pct}
              className="h-1.5 flex-1 overflow-hidden rounded-full bg-white/10">
              <div className={pct === undefined ? "h-full animate-pulse bg-accent/50" : "h-full bg-accent2 transition-[width]"}
                style={{ width: pct === undefined ? "100%" : `${pct}%` }} />
            </div>
            <span className="w-8 text-right">{pct === undefined ? "…" : `${pct}%`}</span>
          </>
        )}
      </div>
      {error && <div role="alert" className="mt-1 break-all text-red-300">{error}</div>}
    </li>
  );
}

export function SFTPTransferFooter({ transfers, termId, onBackground }: {
  transfers: SFTPTransfers;
  termId: string;
  onBackground: () => void;
}) {
  const t = useT();
  const items = useSyncExternalStore(transfers.subscribe, transfers.getSnapshot).filter(item => item.termId === termId);
  if (!items.length) return null;
  const active = items.filter(item => !item.done);
  const done = items.filter(item => item.done).reverse();
  return (
    <section className="mt-3 border-t border-white/10 pt-2">
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-[10px] uppercase tracking-wider opacity-60">{t("ssh.sftp.transfers.heading")}</h3>
        {active.length > 0 && <button type="button" onClick={onBackground}
          className="flex items-center gap-1.5 rounded border border-white/15 bg-white/5 px-2 py-1 text-[11px] text-accent2 hover:bg-white/10">
          <Minus className="h-3.5 w-3.5" />{t("ssh.sftp.transfers.background")}
        </button>}
      </div>
      {active.length > 0 && <p className="mt-1 text-[11px] opacity-70">{t("ssh.sftp.transfers.backgroundHint")}</p>}
      <ul className="max-h-32 divide-y divide-white/10 overflow-y-auto">
        {[...active, ...done].map(item => <TransferRow key={item.opId} item={item} transfers={transfers} />)}
      </ul>
    </section>
  );
}

export function SFTPTransferButton({ transfers, canOpen, onOpen }: {
  transfers: SFTPTransfers;
  canOpen: (termId: string) => boolean;
  onOpen: OpenHost;
}) {
  const items = useSyncExternalStore(transfers.subscribe, transfers.getSnapshot);
  const t = useT();
  const [open, setOpen] = useState(false);
  const anchor = useRef<HTMLButtonElement>(null);
  useEffect(() => { if (!items.length) setOpen(false); }, [items.length]);
  if (!items.length) return null;
  const active = items.filter(item => !item.done);
  const done = items.filter(item => item.done).reverse();
  const failed = done.find(item => item.error && !item.cancelled);
  const pct = active.length === 1 ? percentage(active[0]) : undefined;
  const heading = t("ssh.sftp.transfers.heading");
  const summary = active.length ? t("ssh.sftp.transfers.active", { count: active.length })
    : t(statusKey(failed ?? done[0]));
  return (
    <>
      <button ref={anchor} type="button" title={`${heading} · ${summary}`} aria-expanded={open}
        style={{ "--wails-draggable": "no-drag" } as CSSProperties}
        className="mr-2 flex h-7 items-center gap-1.5 rounded-md border border-white/10 bg-white/5 px-2 text-[11px] hover:bg-white/10"
        onClick={() => setOpen(value => !value)}>
        {failed && <AlertTriangle className="h-3.5 w-3.5 text-red-300" />}
        {active.length ? <ArrowDownUp className="h-3.5 w-3.5 text-accent2" /> : !failed && (
          done[0].cancelled ? <Ban className="h-3.5 w-3.5 opacity-70" /> : <Check className="h-3.5 w-3.5 text-emerald-300" />
        )}
        SFTP
        <span className="tabular-nums">{pct === undefined ? summary : `${pct}%`}</span>
        <ChevronDown className="h-3 w-3 opacity-60" />
      </button>
      <PortalMenu open={open} anchorRef={anchor} onClose={() => setOpen(false)}>
        <section className="w-[min(400px,calc(100vw-32px))] rounded-md bg-[var(--c-bg-2)] px-3 py-2">
          <div className="flex items-center justify-between gap-2 border-b border-white/10 pb-2">
            <h3 className="text-xs font-semibold">{heading}</h3>
            {done.length > 0 && (
              <button type="button" className="text-[11px] opacity-70 hover:opacity-100"
                onClick={() => transfers.dismiss()}>{t("ssh.sftp.transfers.clearFinished")}</button>
            )}
          </div>
          <ul className="max-h-[55vh] divide-y divide-white/10 overflow-y-auto">
            {[...active, ...done].map(item => (
              <TransferRow key={item.opId} item={item} transfers={transfers}
                onOpen={canOpen(item.termId) ? () => { setOpen(false); onOpen(item); } : null} />
            ))}
          </ul>
          {!!active.length && <p className="border-t border-white/10 pt-2 text-[11px] opacity-70">{t("ssh.sftp.transfers.backgroundHint")}</p>}
        </section>
      </PortalMenu>
    </>
  );
}

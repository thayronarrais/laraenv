import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Pause, Play, RefreshCw, ScrollText, X } from 'lucide-react';
import { ClearProjectAppLog, GetProjectAppLogs, SetProjectLogDirectory } from '../../wailsjs/go/main/App';
import { useT } from '../lib/i18n';
import LogJSONTree, { logJSONSearch, type LogJSONValue } from './LogJSONTree';
import './ProjectAppLogs.css';

type LogEntry = { time?: string; environment?: string; level: string; message: string; stack?: string; source: string; context?: LogJSONValue; extra?: LogJSONValue };
type LogSnapshot = { status: string; entries: LogEntry[]; lines: string[]; sources: string[]; truncated: boolean; directory?: string; configuredDirectory?: string; mode?: string; rawLines?: { source: string; text: string }[] };
const levels = ['DEBUG', 'INFO', 'NOTICE', 'WARNING', 'ERROR', 'CRITICAL', 'ALERT', 'EMERGENCY'];

export default function ProjectAppLogs({ projectName, onClose }: { projectName: string | null; onClose(): void }) {
  return projectName === null ? null : <ProjectLogDialog key={projectName} projectName={projectName} onClose={onClose} />;
}

function ProjectLogDialog({ projectName, onClose }: { projectName: string; onClose(): void }) {
  const t = useT();
  const titleID = useId();
  const [snapshot, setSnapshot] = useState<LogSnapshot | null>(null);
  const [busy, setBusy] = useState(true);
  const [failed, setFailed] = useState(false);
  const [following, setFollowing] = useState(true);
  const [query, setQuery] = useState('');
  const [level, setLevel] = useState('all');
  const [source, setSource] = useState('');
  const [editing, setEditing] = useState(false);
  const [directory, setDirectory] = useState('');
  const [confirmation, setConfirmation] = useState<{ directory: string; source: string } | null>(null);
  const [mutating, setMutating] = useState(false);
  const [actionError, setActionError] = useState('');
  const [epoch, setEpoch] = useState(0);
  const mutationRef = useRef(false);
  const generation = useRef(0);
  const mounted = useRef(true);
  const confirmRef = useRef(confirmation); confirmRef.current = confirmation;
  const clearButton = useRef<HTMLButtonElement>(null);
  const cancelButton = useRef<HTMLButtonElement>(null);
  const hadConfirmation = useRef(false);
  const latest = useRef<LogSnapshot | null>(null);
  const followRef = useRef(true);
  const refresh = useRef<() => void>(() => {});
  const viewport = useRef<HTMLDivElement>(null);
  const dialog = useRef<HTMLDivElement>(null);
  const close = useRef(onClose); close.current = onClose;

  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  useEffect(() => {
    if (viewport.current) viewport.current.inert = !!confirmation;
    if (confirmation) cancelButton.current?.focus();
    else if (hadConfirmation.current) clearButton.current?.focus();
    hadConfirmation.current = !!confirmation;
  }, [confirmation]);

  useEffect(() => {
    let alive = true;
    let inFlight = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const read = async () => {
      if (!alive || inFlight || mutationRef.current) return;
      clearTimeout(timer);
      inFlight = true; setBusy(true);
      const version = generation.current;
      try {
        const next: LogSnapshot = await GetProjectAppLogs(projectName);
        if (!alive || version !== generation.current) return;
        if (followRef.current || latest.current === null) setSnapshot(next);
        latest.current = next;
        setFailed(false);
      } catch {
        if (alive && version === generation.current) setFailed(true);
      } finally {
        inFlight = false;
        if (alive) {
          setBusy(false);
          timer = setTimeout(() => { void read(); }, 1500);
        }
      }
    };
    refresh.current = () => { void read(); };
    void read();
    return () => { alive = false; clearTimeout(timer); refresh.current = () => {}; };
  }, [projectName, epoch]);

  useEffect(() => {
    const container = dialog.current!;
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const backdrop = container.parentElement!;
    const siblings = Array.from(document.body.children).filter((node): node is HTMLElement => node instanceof HTMLElement && node !== backdrop);
    const previousInert = siblings.map(node => node.inert);
    siblings.forEach(node => { node.inert = true; });
    container.focus();
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault(); event.stopImmediatePropagation();
        if (mutationRef.current) return;
        if (confirmRef.current) { setConfirmation(null); clearButton.current?.focus(); }
        else close.current();
      } else if (event.key === 'Tab') {
        const scope = container.querySelector('[role="alertdialog"]') ?? container;
        const controls = Array.from(scope.querySelectorAll<HTMLElement>('button:not(:disabled),input:not(:disabled),select:not(:disabled),summary,[tabindex="0"]')).filter(node => !node.matches(':disabled'));
        const first = controls[0]; const last = controls[controls.length - 1];
        if (!first) { event.preventDefault(); return; }
        if (event.shiftKey && (document.activeElement === first || document.activeElement === container)) {
          event.preventDefault(); last?.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault(); first?.focus();
        }
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => {
      window.removeEventListener('keydown', onKey, true);
      siblings.forEach((node, index) => { node.inert = previousInert[index]; });
      if (opener?.isConnected) opener.focus();
    };
  }, []);

  const pause = () => { followRef.current = false; setFollowing(false); };
  const resume = () => {
    followRef.current = true; setFollowing(true);
    if (latest.current) setSnapshot(latest.current);
  };
  const mutate = async (action: () => Promise<unknown>, errorKey: string, resetSource: boolean) => {
    if (mutationRef.current) return;
    mutationRef.current = true; generation.current++;
    setMutating(true); setActionError('');
    try {
      await action();
      if (!mounted.current) return;
      latest.current = null; setSnapshot(null); setBusy(true); setFailed(false);
      followRef.current = true; setFollowing(true);
      setLevel('all'); if (resetSource) setSource('');
      setEditing(false);
    } catch {
      if (mounted.current) setActionError(errorKey);
    } finally {
      mutationRef.current = false;
      if (mounted.current) {
        setMutating(false); setConfirmation(null); setEpoch(value => value + 1);
        clearButton.current?.focus();
      }
    }
  };
  const entries = useMemo(() => {
    const duplicates = new Map<string, number>();
    return (snapshot?.entries ?? []).map(entry => {
      // Stable across polling and eviction of older entries; preserve open details.
      const identity = JSON.stringify([entry.source, entry.time, entry.level, entry.message, entry.context, entry.extra]);
      const occurrence = duplicates.get(identity) ?? 0;
      duplicates.set(identity, occurrence + 1);
      return { ...entry, key: `${identity}:${occurrence}` };
    });
  }, [snapshot]);
  const needle = query.trim().toLocaleLowerCase();
  const filtered = entries.filter(entry => (!source || entry.source === source) && (level === 'all' || entry.level === level)
    && [entry.message, entry.stack, entry.source, entry.time, entry.environment, logJSONSearch(entry.context), logJSONSearch(entry.extra)].join('\n').toLocaleLowerCase().includes(needle));
  const raw = entries.length === 0 && (snapshot?.lines.length ?? 0) > 0;
  const rawLines = raw && level === 'all' ? (snapshot!.rawLines ?? snapshot!.lines.map(text => ({ text, source: snapshot!.sources[0] ?? '' }))).filter(line => (!source || line.source === source) && `${line.source}\n${line.text}`.toLocaleLowerCase().includes(needle)) : [];
  const statusKey: Record<string, string> = { unavailable: 'projects.appLogs.missing', log_directory_required: 'projects.appLogs.directoryRequired', wordpress_logging_disabled: 'projects.appLogs.wordpressDisabled', wordpress_logging_unknown: 'projects.appLogs.wordpressUnknown' };

  useEffect(() => {
    if (followRef.current && viewport.current) viewport.current.scrollTop = viewport.current.scrollHeight;
  }, [snapshot, following, query, level]);

  return createPortal(<div className="app-logs-backdrop">
    <div ref={dialog} role="dialog" aria-modal="true" aria-labelledby={titleID} tabIndex={-1} className="app-logs-dialog">
      <header className="app-logs-header">
        <div><h2 id={titleID}><ScrollText size={18} />{t('projects.appLogs.title')}</h2><p>{projectName}</p></div>
        <button type="button" disabled={mutating || !!confirmation} onClick={onClose} aria-label={t('common.closeTooltip')}><X size={18} /></button>
      </header>
      <fieldset className="app-logs-toolbar" disabled={mutating || !!confirmation}>
        <label className="app-logs-search">{t('projects.appLogs.search')}<input type="search" value={query} onChange={event => setQuery(event.target.value)} /></label>
        <label>{t('projects.appLogs.level')}<select disabled={snapshot?.mode === 'raw'} value={level} onChange={event => setLevel(event.target.value)}>
          <option value="all">{t('projects.appLogs.allLevels')}</option>
          {levels.map(value => <option key={value} value={value}>{value}</option>)}
        </select></label>
        <button type="button" className="app-logs-follow" aria-pressed={following} onClick={following ? pause : resume}>
          {following ? <Pause size={14} /> : <Play size={14} />}{t(following ? 'projects.appLogs.pause' : 'projects.appLogs.follow')}
        </button>
        <button type="button" disabled={busy} onClick={() => { resume(); refresh.current(); }} aria-label={t('projects.appLogs.refresh')} title={t('projects.appLogs.refresh')}><RefreshCw size={16} className={busy ? 'animate-spin' : ''} /></button>
        <label className="app-logs-source">{t('projects.appLogs.file')}<select value={source} onChange={event => { setSource(event.target.value); setActionError(''); }}>
          <option value="">{t('projects.appLogs.allFiles')}</option>
          {snapshot?.sources.map(name => <option key={name} value={name}>{name}</option>)}
        </select></label>
        <button ref={clearButton} type="button" disabled={!source || !snapshot?.directory || !snapshot.sources.includes(source)} onClick={() => { pause(); setEditing(false); setActionError(''); setConfirmation({ directory: snapshot!.directory!, source }); }}>{t('projects.appLogs.clear')}</button>
        <button type="button" onClick={() => { setDirectory(snapshot?.configuredDirectory ?? ''); setEditing(!editing); setActionError(''); }}>{t('projects.appLogs.folder')}</button>
      </fieldset>
      {editing && <form className="app-logs-config" onSubmit={event => { event.preventDefault(); void mutate(() => SetProjectLogDirectory(projectName, directory), 'projects.appLogs.saveFailed', true); }}>
        <label>{t('projects.appLogs.folderLabel')}<input value={directory} disabled={mutating} onChange={event => setDirectory(event.target.value)} /></label>
        <p>{t('projects.appLogs.folderHint')}</p>
        <div><button disabled={mutating || !directory.trim()} type="submit">{t('projects.appLogs.saveFolder')}</button>
          <button disabled={mutating} type="button" onClick={() => { void mutate(() => SetProjectLogDirectory(projectName, ''), 'projects.appLogs.saveFailed', true); }}>{t('projects.appLogs.resetFolder')}</button>
          <button disabled={mutating} type="button" onClick={() => setEditing(false)}>{t('projects.appLogs.cancel')}</button></div>
      </form>}
      {confirmation && <div className="app-logs-confirm" role="alertdialog" aria-modal="true" aria-labelledby={`${titleID}-clear`} aria-describedby={`${titleID}-clear-description`}>
        <h3 id={`${titleID}-clear`}>{t('projects.appLogs.clearTitle')}</h3>
        <p id={`${titleID}-clear-description`}>{t('projects.appLogs.clearDescription', { path: `${confirmation.directory}/${confirmation.source}` })}</p>
        <div><button ref={cancelButton} disabled={mutating} type="button" onClick={() => { setConfirmation(null); clearButton.current?.focus(); }}>{t('projects.appLogs.cancel')}</button>
          <button className="is-danger" disabled={mutating} type="button" onClick={() => { void mutate(() => ClearProjectAppLog(projectName, confirmation.directory, confirmation.source, true), 'projects.appLogs.clearFailed', false); }}>{t('projects.appLogs.clearConfirm')}</button></div>
      </div>}
      {actionError && <div className="app-logs-notice is-error" role="alert">{t(actionError)}</div>}
      {failed && <div className="app-logs-notice is-error" role="alert">{t('projects.appLogs.error')}</div>}
      {snapshot?.truncated && <div className="app-logs-notice">{t('projects.appLogs.truncated')}</div>}
      {!following && <div className="app-logs-notice">{t('projects.appLogs.paused')}</div>}
      <div ref={viewport} role="region" aria-label={t('projects.appLogs.entries')} tabIndex={0} className="app-logs-entries"
        onScroll={event => {
          const box = event.currentTarget;
          if (followRef.current && box.scrollHeight - box.clientHeight - box.scrollTop > 32) pause();
        }}>
        {!snapshot ? <p className="app-logs-empty" role="status">{t(failed ? 'projects.appLogs.retry' : 'projects.appLogs.loading')}</p>
          : statusKey[snapshot.status] ? <p className="app-logs-empty">{t(statusKey[snapshot.status])}</p>
          : entries.length === 0 && !raw ? <p className="app-logs-empty">{t('projects.appLogs.empty')}</p>
          : filtered.length === 0 && rawLines.length === 0 ? <p className="app-logs-empty">{t('projects.appLogs.noMatches')}</p>
          : raw ? <><p className="app-logs-notice">{t('projects.appLogs.raw')}</p><div className="app-logs-raw">{rawLines.map((line, index) => <div key={index}>{!source && <span className="app-log-raw-source">{line.source}</span>}<pre>{line.text}</pre></div>)}</div></>
          : filtered.map(entry => <article key={entry.key} className="app-log-entry" data-level={entry.level}>
            <div className="app-log-meta"><span className="app-log-level">{entry.level}</span><time>{entry.time}</time><span>{entry.source}</span>{entry.environment && <span>{entry.environment}</span>}</div>
            <pre>{entry.message}</pre>
            {entry.context && <LogJSONTree value={entry.context} label={t('projects.appLogs.context')} onInspect={pause} />}
            {entry.extra && <LogJSONTree value={entry.extra} label={t('projects.appLogs.extra')} onInspect={pause} />}
            {entry.stack && <details onToggle={event => { if (event.currentTarget.open) pause(); }}><summary>{t('projects.appLogs.stack')}</summary><pre>{entry.stack}</pre></details>}
          </article>)}
      </div>
      <footer className="app-logs-footer"><span>{t('projects.appLogs.sources')}: {snapshot?.sources.join(', ') || '—'}</span><span>{snapshot?.directory ? `${snapshot.directory}/*.log` : t('projects.appLogs.automatic')}</span></footer>
    </div>
  </div>, document.body);
}

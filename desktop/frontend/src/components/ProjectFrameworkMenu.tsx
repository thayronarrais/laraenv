import { useEffect, useId, useRef, useState } from 'react';
import { ChevronDown, Pencil, Pin, PinOff, Play, Plus, SquareTerminal, Trash2 } from 'lucide-react';
import { DeleteFrameworkCommand, SaveFrameworkCommand, SetFrameworkCommandPinned } from '../../wailsjs/go/main/App';
import { useFrameworkCommands, type FrameworkCommand } from '../frameworkCommands/FrameworkCommands';
import { useT } from '../lib/i18n';
import PortalMenu from './PortalMenu';
import './ProjectFrameworkMenu.css';

type Draft = Pick<FrameworkCommand, 'id' | 'label' | 'command' | 'mode' | 'destructive'>;
const newCommand: Draft = { id: '', label: '', command: '', mode: 'text', destructive: false };

export default function ProjectFrameworkMenu({ project }: { project: string }) {
  const { catalog, run, refresh } = useFrameworkCommands();
  const t = useT();
  const id = useId();
  const trigger = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const pending = useRef(false);
  const loadRevision = useRef(0);
  const [open, setOpen] = useState(false);
  const [loadState, setLoadState] = useState<'ready' | 'loading' | 'failed'>('ready');
  const [draft, setDraft] = useState<Draft | null>(null);
  const [deleting, setDeleting] = useState<FrameworkCommand | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const commands = Array.isArray(catalog[project]) ? catalog[project] : [];
  const pinned = commands.filter(command => command.pinned).slice(0, 2);
  const menuLabel = t('projects.framework.menuFor', { project });

  useEffect(() => {
    if (!open) return;
    // The portal is hidden until its anchor has been measured.
    const frame = requestAnimationFrame(() => {
      if (!menu.current?.contains(document.activeElement)) {
        menu.current?.querySelector<HTMLElement>('input,button:not(:disabled)')?.focus();
      }
    });
    return () => cancelAnimationFrame(frame);
  }, [open, draft?.id, deleting?.id, loadState]);

  const close = () => {
    setOpen(false); setDraft(null); setDeleting(null);
    trigger.current?.focus();
  };
  const execute = (command: FrameworkCommand) => {
    if (open) close();
    run(project, command);
  };
  const reload = async () => {
    const revision = ++loadRevision.current;
    setLoadState('loading'); setError('');
    try {
      await refresh();
      if (revision === loadRevision.current) setLoadState('ready');
    } catch (cause) {
      if (revision !== loadRevision.current) return;
      setLoadState('failed');
      setError(t('projects.errors.generic', { message: String(cause) }));
    }
  };
  const update = async (persist: () => Promise<void>) => {
    if (pending.current) return;
    pending.current = true;
    setBusy(true); setError('');
    try {
      await persist();
      setDraft(null); setDeleting(null);
      await reload();
    } catch (cause) {
      setError(t('projects.errors.generic', { message: String(cause) }));
    } finally { pending.current = false; setBusy(false); }
  };

  return <>
    <button ref={trigger} type="button" aria-label={menuLabel} title={menuLabel} aria-expanded={open}
      aria-controls={open ? id : undefined} onClick={event => {
        event.stopPropagation();
        if (open) close(); else { setOpen(true); void reload(); }
      }}>
      <SquareTerminal size={14} aria-hidden="true" /><span>{t('projects.framework.menu')}</span><ChevronDown size={10} aria-hidden="true" />
    </button>
    {pinned.length > 0 && <div className="project-framework-pins">{pinned.map(command => (
      <button key={command.id} type="button" title={command.command} disabled={busy || loadState !== 'ready'}
        aria-label={t('projects.framework.run', { label: command.label })}
        onClick={event => { event.stopPropagation(); execute(command); }}>
        <Pin size={11} aria-hidden="true" /><span>{command.label}</span>
      </button>
    ))}</div>}
    {!open && error && <p role="alert" className="project-framework-row-error">{error}</p>}
    <PortalMenu open={open} anchorRef={trigger} minWidth={260} onClose={close}>
      <div ref={menu} id={id} role="group" aria-label={menuLabel} className="project-framework-menu" onClick={event => event.stopPropagation()}>
        {loadState !== 'ready' ? <>
          {loadState === 'loading' && <p role="status">{t('projects.framework.loading')}</p>}
          <div className="project-framework-buttons">
            {loadState === 'failed' && <button autoFocus type="button" onClick={() => void reload()}>{t('projects.commands.retry')}</button>}
            <button type="button" onClick={close}>{t('common.close')}</button>
          </div>
        </> : draft ? <form key={draft.id} onSubmit={event => {
          event.preventDefault();
          if (draft.label.trim() && draft.command.trim()) void update(() => SaveFrameworkCommand(
            project, draft.id, draft.label.trim(), draft.command.trim(), draft.mode, draft.destructive,
          ));
        }}>
          <label>{t('projects.framework.label')}
            <input autoFocus required value={draft.label} onChange={event => setDraft({ ...draft, label: event.target.value })} />
          </label>
          <label>{t('projects.framework.command')}
            <input required spellCheck={false} autoComplete="off" className="project-framework-code" value={draft.command}
              onChange={event => setDraft({ ...draft, command: event.target.value })} />
          </label>
          <label>{t('projects.framework.output')}
            <select value={draft.mode} onChange={event => setDraft({ ...draft, mode: event.target.value })}>
              <option value="text">{t('projects.framework.text')}</option>
              <option value="silent">{t('projects.framework.silent')}</option>
              <option value="url">{t('projects.framework.url')}</option>
              <option value="terminal">{t('projects.framework.terminal')}</option>
            </select>
          </label>
          <label className="project-framework-check"><input type="checkbox" checked={draft.destructive}
            onChange={event => setDraft({ ...draft, destructive: event.target.checked })} />{t('projects.framework.confirmBeforeRun')}</label>
          <div className="project-framework-buttons">
            <button type="button" disabled={busy} onClick={() => setDraft(null)}>{t('common.cancel')}</button>
            <button type="submit" disabled={busy || !draft.label.trim() || !draft.command.trim()}>{t('common.save')}</button>
          </div>
        </form> : deleting ? <div>
          <p>{t('projects.framework.remove', { label: deleting.label })}</p>
          <code>{deleting.command}</code>
          <div className="project-framework-buttons">
            <button autoFocus type="button" disabled={busy} onClick={() => setDeleting(null)}>{t('common.cancel')}</button>
            <button type="button" disabled={busy} onClick={() => update(() => DeleteFrameworkCommand(project, deleting.id))}>{t('projects.common.deleteLabel')}</button>
          </div>
        </div> : <>
          {commands.map((command, index) => {
            const atLimit = !command.pinned && pinned.length >= 2;
            const pinLabel = t(command.pinned ? 'projects.framework.unpin' : 'projects.framework.pin', { label: command.label });
            return <div key={command.id} className="project-framework-entry">
              <button type="button" autoFocus={index === 0} title={command.command}
                aria-label={t('projects.framework.run', { label: command.label })} className="project-framework-run"
                onClick={() => execute(command)}><Play size={13} aria-hidden="true" /><span>{command.label}</span></button>
              {command.custom && <>
                <button type="button" title={t('projects.framework.edit', { label: command.label })} disabled={busy}
                  onClick={() => { setError(''); setDraft({ ...command }); }}><Pencil size={13} aria-hidden="true" /></button>
                <button type="button" title={t('projects.framework.remove', { label: command.label })} disabled={busy}
                  onClick={() => { setError(''); setDeleting(command); }}><Trash2 size={13} aria-hidden="true" /></button>
              </>}
              <button type="button" aria-label={pinLabel} aria-pressed={command.pinned}
                title={atLimit ? t('projects.framework.pinLimit') : pinLabel} disabled={busy || atLimit}
                onClick={() => update(() => SetFrameworkCommandPinned(project, command.id, !command.pinned))}>
                {command.pinned ? <PinOff size={13} aria-hidden="true" /> : <Pin size={13} aria-hidden="true" />}
              </button>
            </div>;
          })}
          <div className="project-framework-buttons">
            <button type="button" autoFocus={!commands.length} disabled={busy} onClick={() => { setError(''); setDraft(newCommand); }}>
              <Plus size={14} aria-hidden="true" />{t('projects.framework.add')}
            </button>
            <button type="button" onClick={close}>{t('common.close')}</button>
          </div>
        </>}
        {error && <p role="alert">{error}</p>}
      </div>
    </PortalMenu>
  </>;
}

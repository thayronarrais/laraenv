import { useEffect, useRef, useState } from 'react';
import { ListProjectEnvFiles, ReadProjectEnvFile, RestoreProjectEnvBackup, SaveProjectEnvFile } from '../../wailsjs/go/main/App';
import { useT } from '../lib/i18n';
import { useDialogs } from './dialogs/DialogProvider';
import ProjectEnvTextEditor from './ProjectEnvTextEditor';
import './ProjectEnv.css';

type Props = { projectName: string; onDirtyChange?: (dirty: boolean) => void };
type EnvFile = Awaited<ReturnType<typeof ReadProjectEnvFile>>;
const messages = {
  saved: 'projects.env.saved', restored: 'projects.env.restored', conflict: 'projects.env.conflict',
  loadError: 'projects.env.loadError', saveError: 'projects.env.saveError', restoreError: 'projects.env.restoreError',
} as const;
type Notice = keyof typeof messages;

export default function ProjectEnv(props: Props) {
  return <ProjectEnvEditor key={props.projectName} {...props} />;
}

function ProjectEnvEditor({ projectName, onDirtyChange }: Props) {
  const t = useT();
  const dialogs = useDialogs();
  const [files, setFiles] = useState<string[]>([]);
  const [file, setFile] = useState<EnvFile | null>(null);
  const [draft, setDraft] = useState('');
  const [editorGeneration, setEditorGeneration] = useState(0);
  const [backup, setBackup] = useState(true);
  const [busy, setBusy] = useState(true);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [compare, setCompare] = useState(false);
  const [refresh, setRefresh] = useState(0);
  const inFlight = useRef(false);
  const mounted = useRef(false);
  const dirty = file !== null && draft !== file.content;
  useEffect(() => { onDirtyChange?.(dirty); }, [dirty, onDirtyChange]);

  function display(next: EnvFile, resetEditor = true) {
    if (resetEditor) setEditorGeneration(generation => generation + 1);
    setFile(next);
    setDraft(next.content);
    setCompare(false);
    setNotice(null);
  }

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  useEffect(() => {
    let active = true;
    async function load() {
      setBusy(true);
      setNotice(null);
      try {
        const names = await ListProjectEnvFiles(projectName);
        if (!active) return;
        setFiles(names ?? []);
        if (!names?.length) return;
        const next = await ReadProjectEnvFile(projectName, names.includes('.env') ? '.env' : names[0]);
        if (active) display(next);
      } catch {
        if (active) setNotice('loadError');
      } finally {
        if (active) setBusy(false);
      }
    }
    void load();
    return () => { active = false; };
  }, [projectName, refresh]);

  async function run(operation: () => Promise<void>, errorNotice: Notice) {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    try {
      await operation();
    } catch (error) {
      const code = error instanceof Error ? error.message : error;
      setNotice(code === 'env_conflict' ? 'conflict' : errorNotice);
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  function open(name: string) {
    return run(async () => {
      if (dirty && !await dialogs.confirm({
        title: t('projects.env.discardChanges'), confirmLabel: t('projects.env.discard'), cancelLabel: t('projects.env.cancel'), danger: true,
      })) return;
      if (mounted.current) display(await ReadProjectEnvFile(projectName, name));
    }, 'loadError');
  }

  function save() {
    if (!file || !dirty || busy || notice === 'conflict') return;
    void run(async () => {
      const saved = await SaveProjectEnvFile(projectName, file.name, draft, file.revision, backup);
      display(saved, saved.content !== draft);
      setNotice('saved');
    }, 'saveError');
  }

  function reviewDisk() {
    if (!file) return;
    void run(async () => {
      // Rebase the revision only after the user explicitly opens the disk copy.
      // Keep the draft in Monaco so the next save includes their chosen edits.
      const current = await ReadProjectEnvFile(projectName, file.name);
      setFile(current);
      setCompare(true);
      setNotice(null);
    }, 'conflict');
  }

  function restore(id: string) {
    if (!file) return;
    void run(async () => {
      const confirmed = await dialogs.confirm({
        title: t('projects.env.confirmRestore'), confirmLabel: t('projects.env.restore'), cancelLabel: t('projects.env.cancel'), danger: true,
      });
      if (!confirmed || !mounted.current) return;
      display(await RestoreProjectEnvBackup(projectName, file.name, id, file.revision));
      setNotice('restored');
    }, 'restoreError');
  }

  const success = notice === 'saved' || notice === 'restored';

  return <section className="project-env" aria-label={t('projects.env.tab')} aria-busy={busy}>
    {files.length > 0 && <div className="project-env-toolbar">
      <label>{t('projects.env.file')}
        <select value={file?.name ?? ''} disabled={busy} onChange={event => void open(event.target.value)}>
          {!file && <option value="" disabled>—</option>}
          {files.map(name => <option key={name}>{name}</option>)}
        </select>
      </label>
      {dirty && <span className="project-env-dirty">{t('projects.env.dirty')}</span>}
    </div>}
    {busy && !file && <p role="status">{t('projects.env.loading')}</p>}
    {!busy && !notice && !files.length && <p role="status">{t('projects.env.empty')}</p>}
    {notice && <div role={success ? 'status' : 'alert'} className="project-env-notice">
      {t(messages[notice])}
      {!file && notice === 'loadError' && <button type="button" onClick={() => setRefresh(previous => previous + 1)}>{t('projects.env.retry')}</button>}
      {notice === 'conflict' && <button type="button" disabled={busy} onClick={reviewDisk}>{t('projects.env.reviewDisk')}</button>}
    </div>}
    {file && <>
      {compare && <div className="project-env-disk">
        <h4>{t('projects.env.diskVersion')}</h4>
        <pre tabIndex={0}>{file.content}</pre>
        <button type="button" disabled={busy} onClick={() => void open(file.name)}>{t('projects.env.reload')}</button>
      </div>}
      <div className="project-env-editor" onKeyDownCapture={event => {
        if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
          event.preventDefault();
          event.stopPropagation();
          save();
        }
      }}>
        <ProjectEnvTextEditor key={editorGeneration} name={file.name} draft={draft} readOnly={busy}
          onEdit={value => {
            if (inFlight.current) return;
            setDraft(value);
            if (success) setNotice(null);
          }} />
      </div>
      <div className="project-env-actions">
        <label><input type="checkbox" checked={backup} disabled={busy} onChange={event => setBackup(event.target.checked)} />{t('projects.env.backup')}</label>
        <button type="button" className="btn-primary" disabled={busy || !dirty || notice === 'conflict'} onClick={save}>{t('projects.env.save')}</button>
      </div>
      {!!file.missingKeys?.length && <div className="project-env-keys"><h4>{t('projects.env.missing')}</h4>{file.missingKeys.map(key => <code key={key}>{key}</code>)}</div>}
      {!!file.managedKeys?.length && <div className="project-env-keys"><h4>{t('projects.env.managed')}</h4>{file.managedKeys.map(key => <code key={key}>{key}</code>)}</div>}
      <div className="project-env-backups">
        <h4>{t('projects.env.backups')}</h4>
        {file.backupsUnavailable ? <p role="status">{t('projects.env.backupsUnavailable')}</p> : file.backups?.length ? <ul>{file.backups.map(item => <li key={item.id}>
          <time dateTime={item.createdAt}>{new Date(item.createdAt).toLocaleString()}</time>
          <button type="button" disabled={busy} onClick={() => restore(item.id)}>{t('projects.env.restore')}</button>
        </li>)}</ul> : <p>{t('projects.env.noBackups')}</p>}
      </div>
    </>}
  </section>;
}

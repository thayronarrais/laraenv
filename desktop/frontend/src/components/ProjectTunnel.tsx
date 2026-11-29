import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { Copy, Link, Square } from 'lucide-react';
import { GetProjectTunnel, StartProjectTunnel, StopProjectTunnel } from '../../wailsjs/go/main/App';
import { useT } from '../lib/i18n';

type TunnelStatus = Awaited<ReturnType<typeof GetProjectTunnel>>;

export default function ProjectTunnel({ projectName, onCopy }: { projectName: string; onCopy(url: string): void }) {
  const t = useT();
  const statusID = useId();
  const [status, setStatus] = useState<TunnelStatus | null>(null);
  const [busy, setBusy] = useState(true);
  const [requestError, setRequestError] = useState('');
  const latest = useRef(0);
  const timer = useRef<number>();

  const update = useCallback(async function run(operation: typeof GetProjectTunnel, polling = false) {
    window.clearTimeout(timer.current);
    const request = latest.current + 1;
    latest.current = request;
    if (!polling) {
      setBusy(true);
      setRequestError('');
    }
    try {
      const result = await operation(projectName);
      if (request !== latest.current) return;
      setStatus(result);
      setRequestError('');
      if (result.state === 'starting' || result.state === 'running') {
        const delay = result.state === 'starting' ? 1000 : 3000;
        timer.current = window.setTimeout(() => void run(GetProjectTunnel, true), delay);
      }
    } catch (cause) {
      if (request !== latest.current) return;
      setRequestError(String(cause));
      if (polling || operation === StopProjectTunnel) {
        timer.current = window.setTimeout(() => void run(GetProjectTunnel, true), 3000);
      }
    } finally {
      if (request === latest.current) setBusy(false);
    }
  }, [projectName]);

  useEffect(() => {
    void update(GetProjectTunnel);
    return () => {
      latest.current += 1;
      window.clearTimeout(timer.current);
    };
  }, [update]);

  const active = status?.state === 'starting' || status?.state === 'running';
  const error = requestError || status?.error;
  return <section className="project-detail-section project-tunnel" aria-label={t('projects.tunnel.title')} aria-busy={busy}>
    <h3>{t('projects.tunnel.title')}</h3>
    <p>{t('projects.tunnel.description')}</p>
    {active && <p id={statusID} role="status">
      {t(status?.state === 'starting' ? 'projects.tunnel.starting' : 'projects.tunnel.publicLink')}
    </p>}
    {status?.state === 'running' && status.url && <input type="url" readOnly value={status.url}
      aria-labelledby={statusID} onFocus={event => event.currentTarget.select()} />}
    {error && <p role="alert" className="is-error">{error}</p>}
    <div className="project-development-row">
      {status?.state === 'running' && status.url && <button type="button" className="project-https-toggle"
        disabled={busy} onClick={() => onCopy(status.url)}><Copy size={13} aria-hidden="true" />{t('projects.tunnel.copy')}</button>}
      {status ? <button type="button" className="project-https-toggle" disabled={busy}
        onClick={() => void update(active ? StopProjectTunnel : StartProjectTunnel)}>
        {active ? <Square size={12} aria-hidden="true" /> : <Link size={13} aria-hidden="true" />}
        {t(active ? 'projects.tunnel.stop' : 'projects.tunnel.create')}
      </button> : requestError && <button type="button" className="project-https-toggle" disabled={busy}
        onClick={() => void update(GetProjectTunnel)}>{t('projects.commands.retry')}</button>}
    </div>
  </section>;
}

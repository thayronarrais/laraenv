import { ArrowDown, ArrowUp, GitBranch, LoaderCircle, RefreshCw, Upload } from 'lucide-react';
import { useT } from '../../lib/i18n';
import type { DocumentBuffer } from '../documents/types';
import { stateLabels } from './labels';
import { pullBlockReason, type SourceControlController } from './types';

type Props = { controller: SourceControlController; buffers?: readonly DocumentBuffer[]; pushOpen?: boolean; onTogglePush?(): void };

// Use the checked-out branch's upstream. The push form's selected destination
// has no bearing on where a pull reads from.
export function GitCheckout({ controller: c, buffers = [], pushOpen, onTogglePush }: Props) {
  const t = useT();
  const s = c.snapshot;
  if (!s) return null;
  const last = c.operations.filter(op => op.kind === 'pull').at(-1);
  const pulling = last?.state === 'running' || last?.state === 'cancelling';
  const busy = c.loading || !!c.pending || c.operations.some(op => op.state === 'running' || op.state === 'cancelling');
  const unsaved = buffers.some(buffer => buffer.dirty && buffer.references.some(ref => ref.rootKey === s.repository.rootKey));
  const blocked = unsaved ? 'git.pullUnsaved' : pullBlockReason(s);
  const pushLabel = t('git.push') + '…';
  return <div className="git-checkout">
    <div className="git-sync-row">
      <div className="min-w-0">
        <p className="git-checkout-name" title={s.root.path}>{s.root.label}</p>
        <p className="git-branch"><GitBranch aria-hidden="true"/><span className="truncate" title={s.branch}>{s.detached ? t('git.detached') : s.branch}</span></p>
      </div>
      {onTogglePush && <button type="button" className="workspace-icon-button" aria-label={t('git.refresh')} title={t('git.refresh')} disabled={busy || s.busy} onClick={() => void c.refresh()}><RefreshCw aria-hidden="true"/></button>}
      <button type="button" className="git-pull" disabled={busy || !!blocked}
        title={blocked ? t(blocked) : t('git.pullHint', { upstream: s.upstream })}
        onClick={() => void c.pull()}>
        {pulling ? <LoaderCircle aria-hidden="true" className="animate-spin"/> : <ArrowDown aria-hidden="true"/>}
        {t('git.pull')}
      </button>
      {onTogglePush && <button type="button" className="git-pull git-push-toggle" aria-label={pushLabel} title={pushLabel} aria-expanded={pushOpen} onClick={onTogglePush}><Upload aria-hidden="true"/>{t('git.push')}</button>}
    </div>
    <div className="git-sync-row">
      <span className="truncate" title={s.upstream}>{s.upstream || t('git.noUpstream')}</span>
      {s.upstream && s.countsKnown && <span className="git-sync-counts" title={t('git.trackingHint')}>
        <span className="sr-only">{t('git.ahead')}</span><ArrowUp aria-hidden="true"/>{s.ahead}
        <span className="sr-only">{t('git.behind')}</span><ArrowDown aria-hidden="true"/>{s.behind}
      </span>}
    </div>
    {s.gitOperation && <p>{s.gitOperation}</p>}
    {blocked && !pulling && blocked !== 'git.pullNoUpstream' && <div className={onTogglePush && blocked === 'git.pullDirty' ? 'sr-only' : 'git-pull-hint'}>{t(blocked)}</div>}
    {last && <div className="git-pull-status" role="status">
      <span>{t('git.pull')} · {t(stateLabels[last.state])}</span>
      {pulling && <button type="button" disabled={last.state === 'cancelling'} onClick={() => void c.cancelOperation(last.id)}>{t('git.cancel')}</button>}
      {!pulling && last.output && <details><summary>{t('git.output')}</summary><pre>{last.output}</pre>
        {last.outputTruncated && <p>{t('git.outputTruncated')}</p>}</details>}
    </div>}
  </div>;
}

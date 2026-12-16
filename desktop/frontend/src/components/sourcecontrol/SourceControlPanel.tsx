import { GitBranch, GitCommitHorizontal, RefreshCw, Upload, Search, CheckCircle2, ChevronDown, ChevronRight, Folder, List, LoaderCircle, Minus, Plus } from 'lucide-react';
import { operationLabels, stateLabels } from './labels';
import { useEffect, useId, useMemo, useState } from 'react';
import { useT } from '../../lib/i18n';
import type { DocumentBuffer, WorkspaceDocumentRef } from '../documents/types';
import './GitWorkspace.css';
import { inLayer } from './types';
import { GitCheckout } from './GitCheckout';
import type { GitReviewOrigin } from './gitReviewOperations';
import { GitChangesTree, type GitTreeCollapse } from './GitChangesTree';
import { useSourceControl, type SourceControlOptions } from './useSourceControl';
import type { ExpectedRepositoryState, GitLayer, GitOperation, RepositoryRef, SourceControlController } from './types';
export type SourceControlPanelProps = {
  controller: SourceControlController; buffers?: readonly DocumentBuffer[]; projectView?: boolean;
  reviewSlot?: (node: HTMLDivElement | null) => void; reviewing?: boolean;
  activeReview?: { entryId: string; layer: GitLayer; repositoryKey: string };
  onOpenReview?(ref: RepositoryRef, expected: ExpectedRepositoryState, entryId: string, layer: GitLayer, root: GitReviewOrigin): void;
  onOpenDocument?(ref: WorkspaceDocumentRef): void; onClaimNavigator?(): void;
};
const expandedTree: GitTreeCollapse = {};
const closedTree: GitTreeCollapse = { '': true };

// Keep selection, draft and status updates local to the navigator.
export function WorkspaceSourceControl({ options, ...props }: Omit<SourceControlPanelProps, 'controller'> & { options: SourceControlOptions }) {
  const controller = useSourceControl(options);
  return <SourceControlPanel controller={controller} {...props} />;
}

function branchRef(value: string): string | null {
  const branch = value.startsWith('refs/heads/') ? value.slice(11) : value;
  if (!branch || branch.startsWith('-') || branch.startsWith('+') || branch === '@' || /[\s~^:?*\[\\\x00-\x1f\x7f]/.test(branch) || branch.includes('..') || branch.includes('@{') || branch.startsWith('/') || branch.endsWith('/') || branch.endsWith('.') || branch.includes('//') || branch.split('/').some(part => part.startsWith('.') || part.endsWith('.lock')) || (value.startsWith('refs/') && !value.startsWith('refs/heads/'))) return null;
  return `refs/heads/${branch}`;
}
export function SourceControlPanel({ controller: c, onOpenReview, onOpenDocument, onClaimNavigator, buffers, projectView, reviewSlot, reviewing, activeReview }: SourceControlPanelProps) {
  const t = useT(); const s = c.snapshot;
  const wide = !!reviewSlot;
  const [layout, setLayout] = useState<'tree' | 'list'>('tree');
  const [pushOpen, setPushOpen] = useState(false);
  const staged = useMemo(() => s?.entries.filter(entry => inLayer(entry, 'index')).length ?? 0, [s?.entries]);
  const hasLocal = useMemo(() => s?.entries.some(entry => inLayer(entry, 'worktree')), [s?.entries]);
  const historyId = useId();
  const [collapseByCheckout, setCollapseByCheckout] = useState<Record<string, GitTreeCollapse>>({});
  const collapseKey = (layer: GitLayer) => JSON.stringify([s?.repository.repositoryKey, s?.repository.rootKey, layer]);
  const initial = (layer: GitLayer) => wide && hasLocal && layer === 'index' ? closedTree : expandedTree;
  const collapse = (layer: GitLayer) => collapseByCheckout[collapseKey(layer)] ?? initial(layer);
  const toggle = (layer: GitLayer, path: string) => { const key = collapseKey(layer); setCollapseByCheckout(previous => ({ ...previous, [key]: { ...(previous[key] ?? initial(layer)), [path]: (previous[key] ?? initial(layer))[path] !== true } })); };
  const [remoteId, setRemoteId] = useState(''); const [branch, setBranch] = useState(''); const [setUpstream, setSetUpstream] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);
  useEffect(() => { setHistoryOpen(false); setPushOpen(false); }, [s?.repository.repositoryKey, s?.repository.rootKey]);
  useEffect(() => { setRemoteId(''); setBranch(s?.branch ?? ''); setSetUpstream(false); }, [s?.repository.repositoryKey, s?.repository.rootKey, s?.branch]);
  const running = c.operations.find(op => op.state === 'running' || op.state === 'cancelling');
  const pending = c.pending ?? running?.kind;
  const busy = !!s?.busy || !!pending || c.loading;
  const remote = s?.remotes.find(item => item.id === remoteId && item.canPush); const target = branchRef(branch);
  const hasIndex = staged > 0;
  const completed = c.operations.filter(op => op.state === 'succeeded').sort((a, b) => (Date.parse(a.finishedAt || a.startedAt) || 0) - (Date.parse(b.finishedAt || b.startedAt) || 0));
  const latest = completed[completed.length - 1];
  const renderOperation = (op: GitOperation) => <div key={op.id} className="border-t border-white/10 p-2 text-xs"><p role={op.state === 'failed' || op.state === 'uncertain' ? 'alert' : 'status'}>{t(operationLabels[op.kind])}: {t(stateLabels[op.state])}</p><p>{op.message}</p>{op.output && <pre className="max-h-40 overflow-auto whitespace-pre-wrap break-words">{op.output}</pre>}{op.outputTruncated && <p>{t('git.outputTruncated')}</p>}{(op.state === 'running' || op.state === 'cancelling') && <button type="button" disabled={op.state === 'cancelling'} onClick={() => void c.cancelOperation(op.id)}>{t('git.cancel')}</button>}</div>;
  const commit = s && (wide || hasIndex || c.message || (!projectView && s.entries.length > 0)) && <div className="git-form">
        <textarea className="git-input" aria-label={t('git.message')} placeholder={t('git.message')} rows={1} value={c.message} onChange={event => c.setMessage(event.target.value)} />
        {(wide || hasIndex || c.message) && <>
        <button type="button" className="git-commit" title={t('git.wholeIndex')}
          disabled={busy || !hasIndex || !c.message.trim() || s.hasConflicts || !!s.gitOperation} onClick={() => void c.commit()}>
          {!wide && <GitCommitHorizontal aria-hidden="true"/>}
          {wide && staged ? t('git.commitStaged', { count: staged }) : t('git.commit')}
        </button>
        <p className={wide ? 'sr-only' : undefined}>{t('git.wholeIndex')}</p>
        </>}
      </div>;
  const push = s && <div className="git-form">
        <label className="block">{t('git.remote')}<select className="git-input" value={remoteId} onChange={event => setRemoteId(event.target.value)}><option value="">{t('git.chooseRemote')}</option>{s.remotes.map(item => <option key={item.id} value={item.id} disabled={!item.canPush}>{item.name} — {item.displayURL}{item.disabledReason ? ` (${item.disabledReason})` : ''}</option>)}</select></label>
        <label className="block">{t('git.remoteBranch')}<input className="git-input" value={branch} onChange={event => setBranch(event.target.value)} /></label>
        <label className="block"><input type="checkbox" checked={setUpstream} onChange={event => setSetUpstream(event.target.checked)} /> {t('git.setUpstream')}</label>
        <button type="button" className="git-push" disabled={busy || !remote || !target || s.detached || s.unborn || !!s.gitOperation} onClick={() => { if (remote && target) void c.push({ remoteId: remote.id, remoteBranch: target, setUpstream }); }}><Upload aria-hidden="true"/>{t('git.push')}</button>
      </div>;
  const trees = s && s.entries.length > 0 && <div className="git-changes-scroll">
      {(['index', 'worktree'] as const).map(layer => <GitChangesTree key={collapseKey(layer)} entries={s.entries} layer={layer} query={c.query} collapsed={collapse(layer)}
        layout={wide ? layout : 'compact'} activeId={reviewing && activeReview?.repositoryKey === s.repository.repositoryKey && activeReview.layer === layer ? activeReview.entryId : undefined}
        onToggle={path => toggle(layer, path)} selectedIds={layer === 'index' ? c.selectedIndexIds : c.selectedWorktreeIds} disabled={busy} preparing={pending === (layer === 'index' ? 'unstage' : 'stage')}
        onSelect={(ids, selected) => c.select(layer, ids, selected)}
        onReview={onOpenReview && (id => onOpenReview(s.repository, { snapshotRevision: s.snapshotRevision, indexRevision: s.indexRevision, headOID: s.headOID, branch: s.branch }, id, layer, { label: s.root.label, path: s.root.path }))}
        onAction={ids => void (layer === 'index' ? c.unstage(ids) : c.stage(ids))}
        onOpenDocument={onOpenDocument && (entry => onOpenDocument({ context: s.repository.context, rootKey: s.repository.rootKey, relativePath: entry.relativePath, mode: 'source' }))} />)}
      </div>;
  const search = <label className="git-search"><Search aria-hidden="true"/><span className="sr-only">{t('git.search')}</span>
    <input type="search" className="git-input" placeholder={t(wide ? 'git.filterFiles' : 'git.search')} value={c.query} onChange={event => c.setQuery(event.target.value)} />
  </label>;
  const checkout = s && <GitCheckout controller={c} buffers={buffers} pushOpen={pushOpen} onTogglePush={wide ? () => setPushOpen(open => !open) : undefined} />;
  const heading = <header className="git-panel-heading"><h2><GitBranch aria-hidden="true"/>{t('git.title')}</h2><button type="button" className="workspace-icon-button" aria-label={t('git.refresh')} title={t('git.refresh')} disabled={busy} onClick={() => void c.refresh()}><RefreshCw aria-hidden="true"/></button></header>;
  const state = s && <>
      {!s.entries.length && <p role="status" className="flex items-center gap-1.5 px-2.5 pb-3 text-xs text-white/70"><CheckCircle2 aria-hidden="true" className="h-3.5 w-3.5 text-emerald-400"/>{t('git.clean')}</p>}
      {s.hasConflicts && <p role="status">{t('git.conflicts')}</p>}
    </>;
  const selected = c.selectedWorktreeIds.length + c.selectedIndexIds.length;
  const batchAction = (layer: GitLayer) => {
    const index = layer === 'index';
    const ids = index ? c.selectedIndexIds : c.selectedWorktreeIds;
    const Icon = index ? Minus : Plus;
    const both = c.selectedIndexIds.length > 0 && c.selectedWorktreeIds.length > 0;
    const label = t(index ? 'git.unstageSelected' : 'git.stageSelected');
    return <button type="button" className={index ? 'git-push' : 'git-commit'} disabled={busy || !ids.length}
      aria-label={label} title={label} onClick={() => void (index ? c.unstage(ids) : c.stage(ids))}>
      {pending === (index ? 'unstage' : 'stage') ? <LoaderCircle aria-hidden="true" className="animate-spin"/> : <Icon aria-hidden="true"/>}
      <span>{both ? t(index ? 'git.operation.unstage' : 'git.operation.stage') + ' ' + ids.length : label}</span>
    </button>;
  };
  return <section className={wide ? 'git-panel git-wide' : projectView ? 'git-panel project-git' : 'git-panel'} aria-label={t('git.title')} onFocusCapture={onClaimNavigator} onPointerDownCapture={onClaimNavigator}>
    {(!wide || !s) && heading}
    {c.loading && <p role="status">{t('git.loading')}</p>}
    {c.error && <p role="alert" className="break-words p-2 text-xs">{!projectView && <strong>{t('git.failed')} </strong>}{c.error.message || t('git.unavailable')}</p>}
    {!s && !c.loading && !c.error && <p className="p-2 text-sm">{t('git.unavailable')}</p>}
    {checkout}
    {wide ? <>
      {pushOpen && push}
      <div className="git-workbench" data-reviewing={!!reviewing}>
        <div className="git-picker">
          {s && s.entries.length > 0 && <div className="git-filters">{search}
            <button type="button" className="workspace-icon-button" aria-label={t('git.treeView')} title={t('git.treeView')} aria-pressed={layout === 'tree'} onClick={() => setLayout('tree')}><Folder aria-hidden="true"/></button>
            <button type="button" className="workspace-icon-button" aria-label={t('git.listView')} title={t('git.listView')} aria-pressed={layout === 'list'} onClick={() => setLayout('list')}><List aria-hidden="true"/></button>
          </div>}
          {state}
          {trees}
        </div>
        <div className="git-review-slot" ref={reviewSlot}/>
        {s && <div className="git-batch-bar">
          <span role="status">{t('git.selectedCount', { count: selected })}</span>
          {c.selectedIndexIds.length > 0 && batchAction('index')}
          {(c.selectedWorktreeIds.length > 0 || !c.selectedIndexIds.length) && batchAction('worktree')}
        </div>}
        {commit}
      </div>
    </> : s && <>
      {state}
      {commit}
      {s.entries.length > 0 && search}
      {trees}
      {(!projectView || s.ahead > 0 || latest?.kind === 'commit') && push}
    </>}
    {c.operations.filter(op => op.kind !== 'pull' && op.state !== 'succeeded').map(renderOperation)}
    {latest && <div>
      <button type="button" className="git-operation-summary" aria-expanded={historyOpen} aria-controls={historyId} aria-label={`${t('git.operationHistory')}: ${t(operationLabels[latest.kind])}: ${t(stateLabels[latest.state])} (${completed.length})`} title={`${t('git.operationHistory')}: ${latest.message || t(stateLabels[latest.state])}`} onClick={() => setHistoryOpen(open => !open)}>
        <CheckCircle2 aria-hidden="true"/><span role="status">{t(operationLabels[latest.kind])}: {t(stateLabels[latest.state])}</span><small>{completed.length}</small>{historyOpen ? <ChevronDown aria-hidden="true"/> : <ChevronRight aria-hidden="true"/>}
      </button>
      <div id={historyId} hidden={!historyOpen}>{historyOpen && completed.map(renderOperation)}</div>
    </div>}
  </section>;
}

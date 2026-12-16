import { memo, useId, useLayoutEffect, useMemo, useRef } from 'react';
import { ChevronDown, ChevronRight, FileCode2, FileImage, FileText, Folder, FolderOpen, Minus, Plus, ExternalLink, X, LoaderCircle } from 'lucide-react';
import { layerLabels, selectionLabels } from './labels';
import { useT } from '../../lib/i18n';
import { buildChanges, displayPath, expandedRows, type GitLayout, type GitTreeCollapse } from './gitChangeRows';
import { useGitWindow } from './useGitWindow';
import { selectable, type GitEntry, type GitLayer } from './types';

export type { GitTreeCollapse };
export type GitChangesTreeProps = {
  entries: GitEntry[]; layer: GitLayer; selectedIds: string[]; query: string; collapsed: GitTreeCollapse;
  disabled?: boolean; preparing?: boolean; layout?: GitLayout; activeId?: string;
  onToggle(path: string): void; onSelect(ids: string | string[], selected: boolean): void;
  onReview?(id: string): void; onAction(ids: string[]): void; onOpenDocument?(entry: GitEntry): void;
};

function GroupCheck({ ids, count, label, disabled, onSelect }: {
  ids: string[]; count: number; label: string; disabled: boolean; onSelect: GitChangesTreeProps['onSelect'];
}) {
  const mixed = count > 0 && count < ids.length;
  return <label className="git-check" title={label}>
    <input className="git-group-checkbox" type="checkbox" aria-label={label}
      ref={node => { if (node) node.indeterminate = mixed; }}
      checked={!!count && count === ids.length} disabled={disabled || !ids.length}
      onChange={event => onSelect(ids, event.target.checked)} />
  </label>;
}

type FileActions = Pick<GitChangesTreeProps, 'onReview' | 'onOpenDocument' | 'onAction'> & {
  check(id: string, checked: boolean, range: boolean): void;
};
const indent = (depth: number) => 4 + Math.min(depth, 6) * 11;

function ChangeIcon({ path }: { path: string }) {
  const ext = path.slice(path.lastIndexOf('.') + 1).toLowerCase();
  if (['png', 'jpg', 'jpeg', 'webp', 'gif', 'svg', 'avif', 'ico'].includes(ext)) return <FileImage aria-hidden="true" className="git-file-icon git-image-icon"/>;
  if (['js', 'ts', 'jsx', 'tsx', 'php', 'go'].includes(ext)) return <span aria-hidden="true" className={'git-file-type git-type-' + ext}>{ext.toUpperCase()}</span>;
  if (['md', 'txt', 'log'].includes(ext)) return <FileText aria-hidden="true" className="git-file-icon"/>;
  return <FileCode2 aria-hidden="true" className="git-file-icon"/>;
}

const FileRow = memo(function FileRow({ entry, depth, layer, checked, disabled, actions, position, size, layout, active }: {
  entry: GitEntry; depth: number; layer: GitLayer; checked: boolean; disabled: boolean;
  actions: FileActions; position: number; size: number; layout: GitLayout; active: boolean;
}) {
  const t = useT();
  const checkId = useId();
  const path = displayPath(entry);
  const action = `${t(layer === 'index' ? 'git.unstageFile' : 'git.stageFile')} ${path}`;
  const ActionIcon = layer === 'index' ? Minus : Plus;
  const code = layer === 'index' ? entry.indexCode : entry.worktreeCode;
  const status = entry.disabledReason || t(code === '?' ? 'git.status.untracked' : 'git.status.changed');
  const allowed = selectable(entry, layer);
  return <li className="git-tree-row" data-checked={checked} data-active={active} aria-posinset={position} aria-setsize={size}
    style={{ paddingLeft: indent(depth) }} title={entry.originalPath ? `${entry.originalPath} → ${path}` : path}>
    <label className="git-check" title={entry.disabledReason || t('git.rangeHint')}>
      <input id={checkId} type="checkbox" aria-label={`${t(selectionLabels[layer])} ${path}`} checked={checked} disabled={disabled || !allowed}
        onChange={event => actions.check(entry.id, event.target.checked, (event.nativeEvent as MouseEvent).shiftKey)} />
    </label>
    {layout === 'compact' ? <FileCode2 aria-hidden="true" className="git-file-icon"/> : <ChangeIcon path={path}/>}
    {actions.onReview
      ? <button type="button" className="git-file-name" title={path} aria-label={`${t('git.review')} ${path}`} aria-current={active || undefined} onClick={() => actions.onReview?.(entry.id)}><span>{path.split('/').pop()}</span>{layout === 'list' && path.includes('/') && <small>{path.slice(0, path.lastIndexOf('/'))}</small>}</button>
      : <label className="git-file-name" htmlFor={checkId} title={path}>{path.split('/').pop()}</label>}
    <span className={`git-status ${allowed ? 'git-status-modified' : 'git-status-blocked'}`} title={status} aria-label={status} data-code={code}>{code === '?' ? 'U' : code}</span>
    {actions.onOpenDocument && <button type="button" className="git-action" aria-label={`${t('git.openFile')} ${path}`} title={`${t('git.openFile')} ${path}`} disabled={!entry.relativePath} onClick={() => { if (entry.relativePath) actions.onOpenDocument?.(entry); }}><ExternalLink aria-hidden="true"/></button>}
    <button type="button" className="git-action git-stage-action" disabled={disabled || !allowed} title={entry.disabledReason || action} aria-label={action} onClick={() => actions.onAction([entry.id])}><ActionIcon aria-hidden="true"/></button>
  </li>;
});

export function GitChangesTree(props: GitChangesTreeProps) {
  const { entries, layer, selectedIds, query, collapsed, disabled = false, preparing, onToggle, onAction, onSelect, layout = 'compact' } = props;
  const t = useT();
  const normalized = query.trim().toLocaleLowerCase();
  const searching = !!normalized;
  const { root, eligible, total } = useMemo(() => buildChanges(entries, layer, normalized), [entries, layer, normalized]);
  const rows = useMemo(() => expandedRows(root, collapsed, searching, layout), [root, collapsed, searching, layout]);
  const { list, start, end, style } = useGitWindow(rows.length);
  const checked = useMemo(() => new Set(selectedIds), [selectedIds]);
  // Explicit selections survive filtering. Folder actions only use matches.
  const selected = eligible.filter(id => checked.has(id));
  const matching = searching ? root.ids.filter(id => checked.has(id)).length : selected.length;
  const hidden = selected.length - matching;
  const expanded = searching || collapsed[''] !== true;
  const ActionIcon = layer === 'index' ? Minus : Plus;
  const action = t(layer === 'index' ? 'git.unstageSelected' : 'git.stageSelected');
  const anchor = useRef<string | null>(null);
  const latest = useRef(props);
  const canReview = !!props.onReview;
  const canOpenDocument = !!props.onOpenDocument;
  useLayoutEffect(() => { latest.current = props; });
  // Memoized files must still review against the latest snapshot revision.
  const actions = useMemo<FileActions>(() => ({
    onReview: canReview ? id => latest.current.onReview?.(id) : undefined,
    onOpenDocument: canOpenDocument ? entry => latest.current.onOpenDocument?.(entry) : undefined,
    onAction: ids => latest.current.onAction(ids),
    check(id, value, range) {
      const previous = anchor.current;
      anchor.current = id;
      if (range && previous) {
        const ids = rows.flatMap(row => 'entry' in row && selectable(row.entry, layer) ? [row.entry.id] : []);
        const from = ids.indexOf(previous), to = ids.indexOf(id);
        if (from >= 0 && to >= 0) {
          latest.current.onSelect(ids.slice(Math.min(from, to), Math.max(from, to) + 1), value);
          return;
        }
      }
      latest.current.onSelect(id, value);
    },
  }), [rows, layer, canReview, canOpenDocument]);

  return <section role="group" aria-label={t(layerLabels[layer])} className="git-change-section">
    <div className="git-section-heading">
      {total > 1 && <GroupCheck ids={root.ids} count={matching} disabled={disabled}
        label={t(searching ? 'git.selectMatches' : 'git.selectAll')} onSelect={onSelect} />}
      <button type="button" className="git-section-toggle" disabled={searching} aria-label={t(layerLabels[layer])} aria-expanded={expanded} onClick={() => onToggle('')}>
        {expanded ? <ChevronDown aria-hidden="true"/> : <ChevronRight aria-hidden="true"/>}
        <span title={t(layerLabels[layer])}>{t(layer === 'worktree' ? 'git.changes' : 'git.index')}</span><small>{total}</small>
      </button>
      {selected.length > 0 && <button type="button" className="git-clear" aria-label={t('git.clearSelection')} title={t('git.clearSelection')}
        disabled={disabled} onClick={() => { anchor.current = null; onSelect(selected, false); }}><X aria-hidden="true"/></button>}
      {layout === 'compact' && <button type="button" className="git-action git-batch" title={action} aria-label={action}
        disabled={disabled || !selected.length} onClick={() => onAction(selected)}>
        {preparing ? <LoaderCircle aria-hidden="true" className="animate-spin"/> : <ActionIcon aria-hidden="true"/>}
        {selected.length > 0 && <><span>{t(layer === 'index' ? 'git.operation.unstage' : 'git.operation.stage')}</span>{selected.length}</>}
      </button>}
      {hidden > 0 && <p role="status" className="git-hidden-count">{t('git.hiddenSelection', { count: hidden })}</p>}
    </div>
    {expanded && <ul className="git-tree-list" ref={list} style={style}>
      {rows.slice(start, end).map((row, i) => {
        const position = start + i + 1;
        if ('entry' in row) return <FileRow key={'file:' + row.entry.id} entry={row.entry} position={position} size={rows.length}
          layer={layer} layout={layout} active={props.activeId === row.entry.id} depth={row.depth} disabled={disabled} checked={checked.has(row.entry.id)} actions={actions} />;
        const { folder, expanded: open } = row;
        const picked = folder.ids.filter(id => checked.has(id));
        // A partially selected folder must not silently add unchecked siblings.
        const ids = picked.length ? picked : folder.ids;
        const label = `${t(layer === 'index' ? 'git.unstageFolder' : 'git.stageFolder')} ${folder.path} (${ids.length})`;
        const FolderIcon = open ? FolderOpen : Folder;
        return <li key={'folder:' + folder.path} className="git-tree-row" style={{ paddingLeft: indent(row.depth) }}
          aria-posinset={position} aria-setsize={rows.length}>
          {total > 1 && <GroupCheck ids={folder.ids} count={picked.length} disabled={disabled}
            label={`${t('git.selectFolder')} ${folder.path}`} onSelect={onSelect} />}
          <button type="button" className="git-folder-toggle" disabled={searching} aria-label={folder.path} aria-expanded={open} title={folder.path} onClick={() => onToggle(folder.path)}>
            {open ? <ChevronDown aria-hidden="true"/> : <ChevronRight aria-hidden="true"/>}<FolderIcon aria-hidden="true"/>
            <span>{folder.name}</span><small>{picked.length > 0 && `${picked.length}/`}{folder.count}</small>
          </button>
          <button type="button" className="git-action" aria-label={label} title={label} disabled={disabled || !ids.length} onClick={() => onAction(ids)}><ActionIcon aria-hidden="true"/></button>
        </li>;
      })}
    </ul>}
  </section>;
}

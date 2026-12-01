import { useEffect, useRef, useState } from 'react';
import { ChevronDown, ChevronRight, ChevronUp, FolderInput, GripVertical, Pencil, Trash2 } from 'lucide-react';
import {
  AssignProjectWorkspace, CreateProjectWorkspace, DeleteProjectWorkspace, GetProjectWorkspaces,
  MoveProjectWorkspace, RenameProjectWorkspace, SetProjectWorkspaceCollapsed,
} from '../../wailsjs/go/main/App';
import { EventsOn } from '../../wailsjs/runtime';
import { useI18n, useT } from '../lib/i18n';
import { useDialogs } from './dialogs/DialogProvider';

type Workspace = { id: string; name: string; collapsed: boolean };
type Workspaces = { groups: Workspace[]; assignments: Record<string, string>; ungroupedCollapsed: boolean };
const empty: Workspaces = { groups: [], assignments: {}, ungroupedCollapsed: false };

export function useProjectWorkspaces() {
  const t = useT();
  const dialogs = useDialogs();
  const [state, setState] = useState(empty);
  const [busy, setBusy] = useState(true);
  const [error, setError] = useState('');
  const pending = useRef(false);
  const revision = useRef(0);

  useEffect(() => {
    let active = true;
    const unsubscribe = EventsOn('project:workspaces-changed', (next: Workspaces) => {
      revision.current++;
      setState(next);
    });
    const initialRevision = revision.current;
    GetProjectWorkspaces().then(result => { if (active && revision.current === initialRevision) setState(result ?? empty); })
      .catch(cause => { if (active) setError(String(cause)); })
      .finally(() => { if (active) setBusy(false); });
    return () => { active = false; unsubscribe(); };
  }, []);

  const save = async (operation: () => Promise<Workspaces>) => {
    if (pending.current) return;
    pending.current = true;
    const initialRevision = revision.current;
    setBusy(true);
    setError('');
    try {
      const next = await operation();
      if (revision.current === initialRevision) setState(next);
    }
    catch (cause) { setError(String(cause)); }
    finally { pending.current = false; setBusy(false); }
  };
  const edit = async (group?: Workspace) => {
    const name = await dialogs.prompt({
      title: group ? t('projects.groups.rename', { name: group.name }) : t('projects.groups.create'),
      label: t('projects.groups.name'), defaultValue: group?.name,
    });
    if (name) await save(() => group ? RenameProjectWorkspace(group.id, name) : CreateProjectWorkspace(name));
  };
  const remove = async (group: Workspace) => {
    if (await dialogs.confirm({
      title: t('projects.groups.delete', { name: group.name }), message: t('projects.groups.deleteMessage'),
      confirmLabel: t('projects.common.deleteLabel'), danger: true,
    })) await save(() => DeleteProjectWorkspace(group.id));
  };
  return {
    state, busy, error, edit, remove,
    toggle: (group: Workspace) => save(() => SetProjectWorkspaceCollapsed(group.id, !group.collapsed)),
    move: (id: string, beforeID: string) => save(() => MoveProjectWorkspace(id, beforeID)),
    assign: (project: string, id: string) => save(() => AssignProjectWorkspace(project, id)),
  };
}

type Controls = ReturnType<typeof useProjectWorkspaces>;

export function WorkspaceHeader({ group, count, controls }: {
  group: Workspace; count: number; controls: Controls;
}) {
  const { t, formatNumber } = useI18n();
  const { groups } = controls.state;
  const index = groups.findIndex(entry => entry.id === group.id);
  return <td colSpan={3}>
    <div className="projects-browser__group-heading">
      {group.id && <GripVertical size={13} aria-hidden="true" />}
      <button type="button" className="projects-browser__group-toggle" aria-label={group.name}
        aria-expanded={!group.collapsed} disabled={controls.busy} onClick={() => controls.toggle(group)}>
        {group.collapsed ? <ChevronRight size={14} /> : <ChevronDown size={14} />}
        <span>{group.name}</span><small>{formatNumber(count)}</small>
      </button>
      {group.id && <div className="projects-browser__group-actions">
        <button type="button" title={t('projects.groups.moveUp', { name: group.name })} disabled={controls.busy || index === 0}
          onClick={() => controls.move(group.id, groups[index - 1].id)}><ChevronUp size={14} /></button>
        <button type="button" title={t('projects.groups.moveDown', { name: group.name })} disabled={controls.busy || index === groups.length - 1}
          onClick={() => controls.move(group.id, groups[index + 2]?.id ?? '')}><ChevronDown size={14} /></button>
        <button type="button" title={t('projects.groups.rename', { name: group.name })} disabled={controls.busy}
          onClick={() => controls.edit(group)}><Pencil size={13} /></button>
        <button type="button" title={t('projects.groups.delete', { name: group.name })} disabled={controls.busy}
          onClick={() => controls.remove(group)}><Trash2 size={13} /></button>
      </div>}
    </div>
  </td>;
}

export function WorkspaceAssignment({ project, current, controls }: { project: string; current: string; controls: Controls }) {
  const t = useT();
  const label = t('projects.groups.assign', { project });
  return <label className="projects-browser__assign" title={label} onClick={event => event.stopPropagation()}>
    <FolderInput aria-hidden="true" size={14} />
    <select aria-label={label} value={current} disabled={controls.busy} onChange={event => controls.assign(project, event.target.value)}>
      <option value="">{t('projects.groups.ungrouped')}</option>
      {controls.state.groups.map(group => <option key={group.id} value={group.id}>{group.name}</option>)}
    </select>
  </label>;
}

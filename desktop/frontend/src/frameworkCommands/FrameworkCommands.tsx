import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { ListFrameworkCommands, RunFrameworkCommand } from '../../wailsjs/go/main/App';
import { EventsOn } from '../../wailsjs/runtime';
import { useDialogs } from '../components/dialogs/DialogProvider';
import { useT } from '../lib/i18n';
import { FrameworkOutput, type OutputState } from './FrameworkOutput';

export type FrameworkCommand = {
  id: string; label: string; command: string; mode: string;
  destructive: boolean; pinned: boolean; custom: boolean;
};
export type Catalog = Record<string, FrameworkCommand[]>;
type CommandsContext = {
  catalog: Catalog;
  refresh: () => Promise<void>;
  run: (project: string, command: FrameworkCommand) => void;
};

const context = createContext<CommandsContext>({ catalog: {}, refresh: async () => {}, run: () => {} });
export const FrameworkCommandsProvider = context.Provider;
export const useFrameworkCommands = () => useContext(context);

export function useFrameworkCatalog() {
  const [catalog, setCatalog] = useState<Catalog>({});
  const revision = useRef<symbol | null>(null);
  const refresh = useCallback(async () => {
    const current = Symbol();
    revision.current = current;
    const next = await ListFrameworkCommands();
    if (revision.current === current) setCatalog(next ?? {});
  }, []);
  useEffect(() => {
    const reload = () => { void refresh().catch(error => console.error('[frameworkCommands]', error)); };
    const off = ['project:framework-commands-changed', 'project:added', 'project:removed', 'project:runtime-changed'].map(event => EventsOn(event, reload));
    reload();
    return () => { revision.current = null; off.forEach(unsubscribe => unsubscribe()); };
  }, [refresh]);
  return { catalog, refresh };
}

export function useFrameworkRunner(flash: (message: string) => void, openTerminal: (project: string, command: string) => void) {
  const t = useT();
  const dialogs = useDialogs();
  const [output, setOutput] = useState<OutputState | null>(null);
  const visible = useRef('');
  const pending = useRef(new Set<string>());

  useEffect(() => EventsOn('project:framework-command-output', (chunk: {runID: string; text: string; stream: string}) => {
    if (chunk.runID !== visible.current) return;
    setOutput(previous => previous?.runID === chunk.runID ? {
      ...previous,
      text: (previous.text + chunk.text).slice(-524288),
      stdout: previous.mode === 'url' && chunk.stream === 'stdout' ? (previous.stdout + chunk.text).slice(-524288) : previous.stdout,
    } : previous);
  }), []);

  const run = async (project: string, command: FrameworkCommand) => {
    const key = JSON.stringify([project, command.id]);
    if (pending.current.has(key)) return;
    pending.current.add(key);
    let runID = '';
    try {
      if (command.destructive && !await dialogs.confirm({
        title: t('projects.framework.confirm', { label: command.label, project }),
        message: command.id === 'laravel:migrate:fresh'
          ? t('projects.framework.freshWarning') : command.command,
        confirmLabel: t('projects.framework.run', { label: command.label }), danger: true,
      })) return;

      if (command.mode === 'terminal') {
        openTerminal(project, command.command);
        return;
      }

      runID = crypto.randomUUID();
      if (command.mode !== 'silent') {
        visible.current = runID;
        setOutput({ runID, project, label: command.label, mode: command.mode, status: 'running', text: '', stdout: '', error: '' });
      }
      await RunFrameworkCommand(project, command.id, runID, command.destructive);
      if (visible.current === runID) {
        setOutput(previous => previous?.runID === runID ? { ...previous, status: 'done' } : previous);
      } else {
        flash(t('projects.framework.completed', { label: command.label, project }));
      }
    } catch (error) {
      if (runID && visible.current === runID) {
        setOutput(previous => previous?.runID === runID ? { ...previous, status: 'failed', error: String(error) } : previous);
      } else {
        flash(t('projects.framework.failed', { label: command.label, project, error: String(error) }));
      }
    } finally { pending.current.delete(key); }
  };
  const dialog = output && <FrameworkOutput key={output.runID} output={output} flash={flash}
    onClose={() => { visible.current = ''; setOutput(null); }} />;
  return { run, dialog };
}

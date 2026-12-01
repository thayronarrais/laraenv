// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { I18nProvider } from '../../lib/i18n';
import { DialogProvider } from '../dialogs/DialogProvider';
import ProjectEnv from '../ProjectEnv';

const api = vi.hoisted(() => ({ list: vi.fn(), read: vi.fn(), save: vi.fn(), restore: vi.fn() }));
vi.mock('../../../wailsjs/go/main/App', () => ({
  GetLanguage: async () => 'en',
  ListProjectEnvFiles: api.list,
  ReadProjectEnvFile: api.read,
  SaveProjectEnvFile: api.save,
  RestoreProjectEnvBackup: api.restore,
}));
vi.mock('../../../wailsjs/runtime', () => ({ EventsOn: () => () => {} }));
type Edit = { range: { startLineNumber: number; endLineNumber: number }; text: string };
const monaco = vi.hoisted(() => ({ edit: (_text: string, _changes: Edit[], _undoVersion?: number) => {} }));
vi.mock('@monaco-editor/react', async () => {
  const { useLayoutEffect, useRef } = await import('react');
  function MonacoEditor({ value, onChange, options, onMount }: {
    value: string; onChange(value: string, event: object): void; options: { readOnly: boolean }; onMount?: (...args: object[]) => void;
  }) {
    const version = useRef(1);
    const mounted = useRef(onMount);
    useLayoutEffect(() => {
      mounted.current?.({ getModel: () => ({ getAlternativeVersionId: () => version.current, setEOL: () => {} }) }, { editor: { EndOfLineSequence: { LF: 0 } } });
    }, []);
    monaco.edit = (text, changes, undoVersion) => {
      version.current = undoVersion ?? version.current + 1;
      onChange(text, { changes, isUndoing: undoVersion !== undefined, isRedoing: false });
    };
    return <textarea aria-label="Editor" value={value} onChange={event => {
      const text = event.target.value;
      monaco.edit(text, [{ range: { startLineNumber: 1, endLineNumber: value.split(/\r\n|\r|\n/).length }, text }]);
    }} readOnly={options.readOnly} />;
  }
  return { default: MonacoEditor };
});

const original = { name: '.env', content: 'APP_URL=local', revision: 'r1', backups: [], managedKeys: ['APP_URL'], missingKeys: ['CACHE_STORE'] };
const backup = { id: 'snapshot1', createdAt: '2026-10-12T10:00:00Z' };
const saved = { ...original, content: 'APP_URL=changed', revision: 'r2', backups: [backup] };
const panel = (onDirtyChange = vi.fn(), projectName = 'demo') => <I18nProvider><DialogProvider><ProjectEnv projectName={projectName} onDirtyChange={onDirtyChange} /></DialogProvider></I18nProvider>;
const edit = (value: string) => fireEvent.change(screen.getByRole('textbox', { name: 'Editor' }), { target: { value } });
const flush = () => act(async () => {});

beforeEach(() => {
  vi.resetAllMocks();
  api.list.mockResolvedValue(['.env', '.env.example']);
  api.read.mockResolvedValue(original);
  api.save.mockResolvedValue(saved);
  api.restore.mockResolvedValue({ ...original, revision: 'r3', backups: [backup] });
});
afterEach(cleanup);

it('edits a file, backs up the old contents on save and confirms before restoring them', async () => {
  const dirty = vi.fn();
  render(panel(dirty)); await flush();
  expect(screen.queryByDisplayValue('APP_URL=local')).toBeTruthy();
  expect(screen.getByText('APP_URL')).toBeTruthy();
  expect(screen.getByText('CACHE_STORE')).toBeTruthy();
  edit('APP_URL=changed');
  expect(dirty).toHaveBeenLastCalledWith(true);
  fireEvent.click(screen.getByRole('button', { name: 'Save' })); await flush();
  expect(api.save).toHaveBeenCalledWith('demo', '.env', 'APP_URL=changed', 'r1', true);
  expect(dirty).toHaveBeenLastCalledWith(false);
  edit('UNSAVED=true');
  fireEvent.click(screen.getByRole('button', { name: 'Restore backup' }));
  expect(api.restore).not.toHaveBeenCalled();
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Cancel' })); await flush();
  expect(screen.getByDisplayValue('UNSAVED=true')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Restore backup' }));
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Restore backup' })); await flush();
  expect(api.restore).toHaveBeenCalledWith('demo', '.env', 'snapshot1', 'r2');
  expect(screen.getByDisplayValue('APP_URL=local')).toBeTruthy();
  expect(dirty).toHaveBeenLastCalledWith(false);
});

it('preserves the draft on conflict and lets the user compare against the latest disk revision before saving', async () => {
  render(panel()); await flush();
  api.save.mockRejectedValueOnce('env_conflict');
  edit('APP_URL=mine');
  fireEvent.click(screen.getByRole('checkbox', { name: 'Back up before saving' }));
  fireEvent.click(screen.getByRole('button', { name: 'Save' })); await flush();
  expect(screen.getByDisplayValue('APP_URL=mine')).toBeTruthy();
  expect(screen.getByRole('alert').textContent).toContain('changed on disk');
  api.read.mockResolvedValue({ ...original, revision: 'external', content: 'APP_URL=theirs' });
  fireEvent.click(screen.getByRole('button', { name: 'Compare with disk' })); await flush();
  expect(screen.getByText('APP_URL=theirs')).toBeTruthy();
  expect(screen.getByDisplayValue('APP_URL=mine')).toBeTruthy();
  edit('APP_URL=merged');
  fireEvent.click(screen.getByRole('button', { name: 'Save' })); await flush();
  expect(api.save).toHaveBeenLastCalledWith('demo', '.env', 'APP_URL=merged', 'external', false);
});

it('allows cancelling a file switch and preserves the draft when the next file cannot be read', async () => {
  render(panel()); await flush();
  edit('APP_URL=mine');
  const changeFile = () => fireEvent.change(screen.getByRole('combobox', { name: 'Environment file' }), { target: { value: '.env.example' } });
  changeFile();
  const outerEscape = vi.fn();
  window.addEventListener('keydown', outerEscape, { once: true });
  fireEvent.keyDown(screen.getByRole('button', { name: 'Cancel' }), { key: 'Escape' }); await flush();
  window.removeEventListener('keydown', outerEscape);
  expect(outerEscape).not.toHaveBeenCalled();
  expect(screen.getByDisplayValue('APP_URL=mine')).toBeTruthy();
  changeFile(); api.read.mockRejectedValueOnce(new Error('secret content'));
  fireEvent.click(screen.getByRole('button', { name: 'Discard changes' })); await flush();
  expect(screen.getByDisplayValue('APP_URL=mine')).toBeTruthy();
  expect(screen.getByRole('alert').textContent).not.toContain('secret content');
  changeFile(); api.read.mockResolvedValue({ ...original, name: '.env.example', content: 'APP_URL=example' });
  fireEvent.click(screen.getByRole('button', { name: 'Discard changes' })); await flush();
  expect(screen.getByDisplayValue('APP_URL=example')).toBeTruthy();
});

it('preserves the original byte-order mark and Windows line endings when Monaco returns plain text', async () => {
  api.read.mockResolvedValue({ ...original, content: '\uFEFFONE=1\r\nTWO=2\r\n' });
  render(panel()); await flush();
  edit('ONE=1\nTWO=new\n');
  fireEvent.click(screen.getByRole('button', { name: 'Save' })); await flush();
  expect(api.save).toHaveBeenCalledWith('demo', '.env', '\uFEFFONE=1\r\nTWO=new\r\n', 'r1', true);
});

it('can retry a failed list and shows an empty state without exposing raw bridge errors', async () => {
  api.list.mockRejectedValueOnce('PASSWORD=do-not-log').mockResolvedValueOnce([]);
  render(panel()); await flush();
  expect(screen.getByRole('alert').textContent).not.toContain('PASSWORD');
  fireEvent.click(screen.getByRole('button', { name: 'Try again' })); await flush();
  expect(screen.getByText('No environment files in this project.')).toBeTruthy();
  expect(screen.queryByRole('textbox')).toBeNull();
});

it('distinguishes an unavailable backup list from an empty list and allows saving without backup', async () => {
  api.read.mockResolvedValue({ ...original, backupsUnavailable: true });
  render(panel()); await flush();
  const backups = screen.getByRole('heading', { name: 'Backups' }).parentElement!;
  expect(within(backups).queryByText('No backups yet.')).toBeNull();
  expect(within(backups).getByRole('status').textContent).toContain('Could not load the backups');
  edit('APP_URL=mine');
  fireEvent.click(screen.getByRole('checkbox', { name: 'Back up before saving' }));
  fireEvent.click(screen.getByRole('button', { name: 'Save' })); await flush();
  expect(api.save).toHaveBeenCalledWith('demo', '.env', 'APP_URL=mine', 'r1', false);
  expect(screen.getByText('Changes saved.')).toBeTruthy();
});

it('preserves mixed line endings across a distant edit, an insertion, and subsequent changes to the draft', async () => {
  api.read.mockResolvedValue({ ...original, content: '\uFEFFA=1\r\nB=2\nC=3\rD=4\r\nE=5' });
  api.save.mockImplementation(async (_project, _name, content) => ({ ...original, content, revision: 'r2' }));
  render(panel()); await flush();
  act(() => monaco.edit('A=1\nB=2\nC=3\nD=4\nE=7', [{ range: { startLineNumber: 5, endLineNumber: 5 }, text: '7' }]));
  fireEvent.click(screen.getByRole('button', { name: 'Save' })); await flush();
  expect(api.save.mock.calls[0][2]).toBe('\uFEFFA=1\r\nB=2\nC=3\rD=4\r\nE=7');
  act(() => monaco.edit('A=1\nB=2\nNEW=0\nC=3\nD=4\nE=7', [{ range: { startLineNumber: 2, endLineNumber: 2 }, text: '\nNEW=0' }]));
  act(() => monaco.edit('A=1\nB=2\nNEW=0\nC=3\nD=9\nE=7', [{ range: { startLineNumber: 5, endLineNumber: 5 }, text: '9' }]));
  fireEvent.click(screen.getByRole('button', { name: 'Save' })); await flush();
  expect(api.save.mock.calls[1][2]).toBe('\uFEFFA=1\r\nB=2\nNEW=0\nC=3\rD=9\r\nE=7');
});

it('restores the original mixed separators when undoing a multiline deletion', async () => {
  api.read.mockResolvedValue({ ...original, content: 'A=1\r\nB=2\nC=3\r\nD=4' });
  render(panel()); await flush();
  act(() => monaco.edit('A=1\nD=4', [{ range: { startLineNumber: 1, endLineNumber: 3 }, text: '' }]));
  act(() => monaco.edit('A=1\nB=2\nC=3\nD=4', [{ range: { startLineNumber: 1, endLineNumber: 1 }, text: '\nB=2\nC=3' }], 1));
  expect((screen.getByRole('button', { name: 'Save' }) as HTMLButtonElement).disabled).toBe(true);
});

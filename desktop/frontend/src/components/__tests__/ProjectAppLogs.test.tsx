// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import ProjectAppLogs from '../ProjectAppLogs';
import { I18nProvider } from '../../lib/i18n';

const api = vi.hoisted(() => ({ read: vi.fn(), clear: vi.fn(), configure: vi.fn() }));
vi.mock('../../../wailsjs/go/main/App', () => ({
  GetLanguage: async () => 'en', SetLanguage: async () => {},
  GetProjectAppLogs: (name: string) => api.read(name),
  ClearProjectAppLog: (...args: unknown[]) => api.clear(...args),
  SetProjectLogDirectory: (...args: unknown[]) => api.configure(...args),
}));
vi.mock('../../../wailsjs/runtime', () => ({ EventsOn: () => () => {} }));
const entry = (message: string, level = 'ERROR') => ({ time: '2026-11-15 12:00:00', level, message, source: 'laravel.log', stack: level === 'ERROR' ? '#0 example.php:10' : '' });
const snapshot = (message = 'Broken request') => ({ status: 'available', entries: [entry(message), entry('Recovered', 'INFO')], sources: ['laravel.log'], lines: [], truncated: false });
const panel = (projectName: string | null = 'demo', onClose = vi.fn()) => <I18nProvider><ProjectAppLogs projectName={projectName} onClose={onClose} /></I18nProvider>;
const flush = async () => { await act(async () => { await Promise.resolve(); }); };
beforeEach(() => { vi.useFakeTimers(); api.read.mockReset().mockResolvedValue(snapshot()); api.clear.mockReset().mockResolvedValue(undefined); api.configure.mockReset().mockResolvedValue(undefined); });
afterEach(() => { cleanup(); vi.useRealTimers(); });

describe('Laravel application logs', () => {
  it('ignores a pre-clear read that completes after clearing and cancels confirmation with Escape', async () => {
    api.read.mockResolvedValue({ ...snapshot(), directory: 'storage/logs' });
    const close = vi.fn(); render(panel('demo', close)); await flush();
    fireEvent.change(screen.getByRole('combobox', { name: 'File' }), { target: { value: 'laravel.log' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear log' })); await flush();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.keyDown(document.activeElement!, { key: 'Escape' }); await flush();
    expect(close).not.toHaveBeenCalled();
    expect(api.clear).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Clear log' }));
    let resolveOld!: (value: ReturnType<typeof snapshot>) => void;
    api.read.mockImplementationOnce(() => new Promise(resolve => { resolveOld = resolve; }));
    await act(async () => { await vi.advanceTimersByTimeAsync(1500); });
    fireEvent.click(screen.getByRole('button', { name: 'Clear log' })); await flush();
    api.read.mockResolvedValue({ ...snapshot(), directory: 'storage/logs', entries: [], lines: [] });
    fireEvent.click(screen.getByRole('button', { name: 'Empty this file' })); await flush();
    await act(async () => { resolveOld(snapshot('Stale content')); });
    expect(screen.queryByText('Stale content')).toBeNull();
    expect(screen.getByText('The log files are empty.')).toBeTruthy();
  });

  it('keeps folder editing open and preserves the snapshot after a failed save', async () => {
    render(panel()); await flush();
    fireEvent.click(screen.getByRole('button', { name: 'Log folder' })); await flush();
    fireEvent.change(screen.getByRole('textbox', { name: 'Folder relative to the project' }), { target: { value: '../outside' } });
    api.configure.mockRejectedValueOnce(new Error('invalid'));
    fireEvent.click(screen.getByRole('button', { name: 'Save folder' })); await flush();
    expect(screen.getByRole('alert').textContent).toContain('Could not save');
    expect(screen.getByRole('textbox', { name: 'Folder relative to the project' })).toBeTruthy();
    expect(screen.getByText('Broken request')).toBeTruthy();
  });
  it('requires explicit confirmation for a selected file and refreshes after clearing', async () => {
    api.read.mockResolvedValue({ ...snapshot(), directory: 'storage/logs', mode: 'laravel' });
    render(panel()); await flush();
    expect((screen.getByRole('button', { name: 'Clear log' }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(screen.getByRole('combobox', { name: 'File' }), { target: { value: 'laravel.log' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear log' })); await flush();
    expect(screen.getByRole('alertdialog').textContent).toContain('storage/logs/laravel.log');
    expect(api.clear).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' })); await flush();
    expect(api.clear).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Clear log' })); await flush();
    api.read.mockResolvedValue({ ...snapshot(), directory: 'storage/logs', entries: [], lines: [] });
    fireEvent.click(screen.getByRole('button', { name: 'Empty this file' })); await flush();
    expect(api.clear).toHaveBeenCalledWith('demo', 'storage/logs', 'laravel.log', true);
    expect(screen.getByText('The log files are empty.')).toBeTruthy();
    expect(screen.queryByText('Broken request')).toBeNull();
  });

  it('configures and resets a generic project folder and filters raw lines by file', async () => {
    api.read.mockResolvedValue({ ...snapshot(), status: 'log_directory_required', entries: [], sources: [], mode: 'raw' });
    render(panel()); await flush();
    expect(screen.getByText('Choose a log folder for this project.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Log folder' })); await flush();
    fireEvent.change(screen.getByRole('textbox', { name: 'Folder relative to the project' }), { target: { value: 'var/log' } });
    api.read.mockResolvedValue({ ...snapshot(), directory: 'var/log', configuredDirectory: 'var/log', mode: 'raw', entries: [], sources: ['app.log', 'worker.log'], lines: ['one', 'two'], rawLines: [{ source: 'app.log', text: 'one' }, { source: 'worker.log', text: 'two' }] });
    fireEvent.click(screen.getByRole('button', { name: 'Save folder' })); await flush();
    expect(api.configure).toHaveBeenCalledWith('demo', 'var/log');
    fireEvent.change(screen.getByRole('combobox', { name: 'File' }), { target: { value: 'worker.log' } });
    expect(screen.getByText('two')).toBeTruthy();
    expect(screen.queryByText('one')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Log folder' })); await flush();
    fireEvent.click(screen.getByRole('button', { name: 'Restore automatic detection' })); await flush();
    expect(api.configure).toHaveBeenLastCalledWith('demo', '');
  });

  it('shows WordPress logging status and preserves logs when clearing fails', async () => {
    api.read.mockResolvedValue({ ...snapshot(), status: 'wordpress_logging_disabled', entries: [], sources: [], mode: 'raw' });
    render(panel()); await flush();
    expect(screen.getByText('Enable WP_DEBUG and WP_DEBUG_LOG in wp-config.php to read WordPress logs automatically.')).toBeTruthy();
    api.read.mockResolvedValue({ ...snapshot(), directory: 'wp-content', mode: 'raw', entries: [], sources: ['debug.log'], lines: ['PHP Warning'], rawLines: [{ source: 'debug.log', text: 'PHP Warning' }] });
    fireEvent.click(screen.getByRole('button', { name: 'Refresh logs' })); await flush();
    fireEvent.change(screen.getByRole('combobox', { name: 'File' }), { target: { value: 'debug.log' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear log' })); await flush();
    api.clear.mockRejectedValueOnce(new Error('locked'));
    fireEvent.click(screen.getByRole('button', { name: 'Empty this file' })); await flush();
    expect(screen.getByText('PHP Warning')).toBeTruthy();
    expect(screen.getByRole('alert').textContent).toContain('Could not clear');
  });
  it('renders nested context lazily, preserves scalar types and searches hidden context values', async () => {
    const context = { kind: 'object', children: [
      { name: 'order', kind: 'object', children: [
        { name: 'id', kind: 'number', text: '9007199254740993' },
        { name: 'active', kind: 'boolean', text: 'false' },
        { name: 'note', kind: 'null', text: 'null' },
        { name: 'password', kind: 'string', text: '[redacted]' },
      ] },
      { name: 'items', kind: 'array', children: [{ name: '0', kind: 'string', text: '<img src=x onerror=alert(1)>' }] },
    ] };
    const extra = { kind: 'object', children: [{ name: 'request_id', kind: 'string', text: 'request-abc' }] };
    api.read.mockResolvedValue({ ...snapshot(), entries: [{ ...entry('Broken request'), context, extra }, entry('Other request', 'INFO')] });
    render(panel()); await flush();
    expect(screen.queryByText('9007199254740993')).toBeNull();
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: '9007199254740993' } });
    expect(screen.getByText('Broken request')).toBeTruthy();
    expect(screen.queryByText('Other request')).toBeNull();
    const contextDetails = screen.getByText('Context').closest('details')!;
    expect(contextDetails.open).toBe(false);
    contextDetails.open = true; fireEvent(contextDetails, new Event('toggle'));
    const orderDetails = screen.getByText('"order"').closest('details')!;
    orderDetails.open = true; fireEvent(orderDetails, new Event('toggle'));
    expect(screen.getByText('9007199254740993')).toBeTruthy();
    expect(screen.getByText('false')).toBeTruthy();
    expect(screen.getByText('null')).toBeTruthy();
    expect(screen.getByText('"[redacted]"')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Follow latest' })).toBeTruthy();
    const items = screen.getByText('"items"').closest('details')!;
    items.open = true; fireEvent(items, new Event('toggle'));
    expect(screen.getByText('"<img src=x onerror=alert(1)>"')).toBeTruthy();
    expect(document.querySelector('img')).toBeNull();
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'request-abc' } });
    expect(screen.getByText('Broken request')).toBeTruthy();
    expect(screen.queryByText('Other request')).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Level' }), { target: { value: 'INFO' } });
    expect(screen.getByText('No entries match your filters.')).toBeTruthy();
  });

  it('retains open context across polling and distinguishes equal messages with different contexts', async () => {
    const context = { kind: 'object', children: [{ name: 'id', kind: 'number', text: '1' }] };
    const extraEntry = { ...entry('Broken request'), context: { kind: 'object', children: [{ name: 'id', kind: 'number', text: '2' }] } };
    api.read.mockResolvedValue({ ...snapshot(), entries: [{ ...entry('Broken request'), context }, extraEntry] });
    render(panel()); await flush();
    const sections = screen.getAllByText('Context').map(label => label.closest('details')!);
    sections[0].open = true; fireEvent(sections[0], new Event('toggle'));
    expect(screen.getByText('1')).toBeTruthy();
    expect(screen.queryByText('2')).toBeNull();
    // Flush the browser's native toggle event before resuming (the explicit
    // event above makes the assertion immediate under jsdom).
    await act(async () => { await vi.advanceTimersByTimeAsync(0); });
    fireEvent.click(screen.getByRole('button', { name: 'Follow latest' }));
    await act(async () => { await vi.advanceTimersByTimeAsync(1500); });
    expect(screen.getAllByText('Context')[0].closest('details')!.open).toBe(true);
    api.read.mockResolvedValue({ ...snapshot(), entries: [extraEntry] });
    await act(async () => { await vi.advanceTimersByTimeAsync(1500); });
    expect(screen.queryByText('1')).toBeNull();
    expect(screen.getByText('Context').closest('details')!.open).toBe(false);
  });

  it('shows the initial read even when following was paused before it completed', async () => {
    let finish!: (value: ReturnType<typeof snapshot>) => void;
    api.read.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
    render(panel()); await flush();
    fireEvent.click(screen.getByRole('button', { name: 'Pause following' }));
    await act(async () => { finish(snapshot()); });
    expect(screen.getByText('Broken request')).toBeTruthy();
    expect(screen.queryByText('Reading application logs…')).toBeNull();
  });

  it('filters entries and searches stack traces, with details collapsed initially', async () => {
    render(panel()); await flush();
    expect(screen.getByText('Broken request')).toBeTruthy();
    expect(document.querySelector('details')?.open).toBe(false);
    fireEvent.change(screen.getByRole('combobox', { name: 'Level' }), { target: { value: 'INFO' } });
    expect(screen.queryByText('Broken request')).toBeNull();
    expect(screen.getByText('Recovered')).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Level' }), { target: { value: 'all' } });
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'EXAMPLE.PHP' } });
    expect(screen.getByText('Broken request')).toBeTruthy();
    expect(screen.queryByText('Recovered')).toBeNull();
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'not present' } });
    expect(screen.getByText('No entries match your filters.')).toBeTruthy();
  });

  it('polls without overlap, freezes the visible snapshot on scroll-up and resumes at the latest entries', async () => {
    render(panel()); await flush();
    const viewport = screen.getByRole('region', { name: 'Log entries' });
    Object.defineProperties(viewport, { scrollHeight: { value: 1000, configurable: true }, clientHeight: { value: 200, configurable: true } });
    fireEvent.scroll(viewport, { target: { scrollTop: 200 } });
    api.read.mockResolvedValue(snapshot('Newest request'));
    await act(async () => { await vi.advanceTimersByTimeAsync(1500); });
    expect(api.read).toHaveBeenCalledTimes(2);
    expect(screen.getByText('Broken request')).toBeTruthy();
    expect(screen.queryByText('Newest request')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Follow latest' }));
    expect(screen.getByText('Newest request')).toBeTruthy();
    expect(viewport.scrollTop).toBe(1000);
  });

  it('ignores stale responses after switching project and stops reading when closed', async () => {
    let resolveOld!: (value: ReturnType<typeof snapshot>) => void;
    api.read.mockImplementationOnce(() => new Promise(resolve => { resolveOld = resolve; }));
    const view = render(panel()); await flush();
    await act(async () => { await vi.advanceTimersByTimeAsync(6000); });
    expect(api.read).toHaveBeenCalledTimes(1);
    view.rerender(panel('other')); await flush();
    await act(async () => { resolveOld(snapshot('Old project')); });
    expect(screen.queryByText('Old project')).toBeNull();
    expect(api.read).toHaveBeenLastCalledWith('other');
    view.rerender(panel(null)); await flush();
    const calls = api.read.mock.calls.length;
    await act(async () => { await vi.advanceTimersByTimeAsync(6000); });
    expect(api.read).toHaveBeenCalledTimes(calls);
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('distinguishes absent logs, empty logs, truncated results and read failure with retry', async () => {
    api.read.mockResolvedValueOnce({ ...snapshot(), status: 'unavailable', entries: [], sources: [] });
    render(panel()); await flush();
    expect(screen.getByText('No log files found yet.')).toBeTruthy();
    api.read.mockResolvedValueOnce({ ...snapshot(), entries: [] });
    fireEvent.click(screen.getByRole('button', { name: 'Refresh logs' })); await flush();
    expect(screen.getByText('The log files are empty.')).toBeTruthy();
    api.read.mockRejectedValueOnce(new Error('unavailable file'));
    fireEvent.click(screen.getByRole('button', { name: 'Refresh logs' })); await flush();
    expect(screen.getByRole('alert').textContent).toContain('Could not read application logs.');
    api.read.mockResolvedValueOnce({ ...snapshot(), truncated: true });
    fireEvent.click(screen.getByRole('button', { name: 'Refresh logs' })); await flush();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByText('Showing a limited recent history. Older or oversized content may be omitted.')).toBeTruthy();
  });

  it('shows unparsed logs as text and does not render markup', async () => {
    api.read.mockResolvedValue({ ...snapshot(), entries: [], lines: ['<img src=x onerror=alert(1)>'] });
    render(panel()); await flush();
    expect(screen.getByText('<img src=x onerror=alert(1)>')).toBeTruthy();
    expect(document.querySelector('img')).toBeNull();
  });

  it('supports Escape and restores focus to the launching button', async () => {
    const opener = document.createElement('button'); document.body.append(opener); opener.focus();
    const close = vi.fn();
    const view = render(panel('demo', close)); await flush();
    expect(screen.getByRole('dialog').contains(document.activeElement)).toBe(true);
    fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
    expect(close).toHaveBeenCalledOnce();
    view.unmount();
    expect(document.activeElement).toBe(opener); opener.remove();
  });
});

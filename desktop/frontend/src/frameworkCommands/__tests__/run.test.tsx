// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterAll, afterEach, beforeAll, beforeEach, expect, it, vi } from 'vitest';
import { DialogProvider } from '../../components/dialogs/DialogProvider';
import { I18nProvider } from '../../lib/i18n';
import { useFrameworkRunner, type FrameworkCommand } from '../FrameworkCommands';

const api = vi.hoisted(() => ({ run: vi.fn(), terminal: vi.fn(), flash: vi.fn(), copy: vi.fn(), openURL: vi.fn(),
  listeners: new Map<string,(chunk: unknown) => void>() }));
vi.mock('../../../wailsjs/go/main/App', () => ({
  GetLanguage: async () => 'en', GetLanguageOverrides: async () => ({}), SetLanguage: async () => {},
  RunFrameworkCommand: api.run, OpenURL: api.openURL, ListFrameworkCommands: async () => ({}),
}));
vi.mock('../../../wailsjs/runtime', () => ({
  EventsOn: (event: string, handler: (chunk: unknown) => void) => {
    api.listeners.set(event, handler); return () => api.listeners.delete(event);
  }, ClipboardSetText: api.copy,
}));
const linkCmd: FrameworkCommand = { id: 'custom:link', label: 'Login link', command: 'php artisan login',
  mode: 'url', custom: true, pinned: false, destructive: false };
function View({ command }: { command: FrameworkCommand }) {
  const { run, dialog } = useFrameworkRunner(api.flash, api.terminal);
  return <><button onClick={() => void run('store', command)}>Start</button>{dialog}</>;
}
const mount = (command: FrameworkCommand) => render(<I18nProvider><DialogProvider><View command={command}/></DialogProvider></I18nProvider>);
const start = () => fireEvent.click(screen.getByRole('button', { name: 'Start' }));
// jsdom lacks the browser's native modal dialog implementation.
beforeAll(() => {
  Object.defineProperties(HTMLDialogElement.prototype, {
    showModal: { configurable: true, value: function(this: HTMLDialogElement) { this.open = true; } },
    close: { configurable: true, value: function(this: HTMLDialogElement) { this.open = false; } },
  });
});
afterAll(() => {
  Reflect.deleteProperty(HTMLDialogElement.prototype, 'showModal');
  Reflect.deleteProperty(HTMLDialogElement.prototype, 'close');
});
beforeEach(() => {
  vi.clearAllMocks(); api.listeners.clear();
  api.run.mockResolvedValue(undefined); api.openURL.mockResolvedValue(undefined); api.copy.mockResolvedValue(true);
});
afterEach(cleanup);

it('streams output by run ID and extracts complete links from stdout only', async () => {
  let finish!: () => void;
  api.run.mockImplementation(() => new Promise<void>(resolve => { finish = resolve; }));
  mount(linkCmd); start();
  const dialog = await screen.findByRole('dialog');
  const id = api.run.mock.calls[0][2];
  const emit = (runID: string, stream: string, text: string) => api.listeners.get('project:framework-command-output')!({ runID, stream, text });
  act(() => {
    emit('other', 'stdout', 'unexpected command');
    emit(id, 'stdout', 'Open https://example.');
    emit(id, 'stdout', 'test/login?q=1\n');
    emit(id, 'stderr', 'See https://errors.test\n');
  });
  expect(dialog.textContent).toContain('Open https://example.test/login?q=1');
  expect(dialog.textContent).not.toContain('unexpected command');
  expect(within(dialog).getByText('Running…')).toBeTruthy();
  fireEvent.click(within(dialog).getByRole('button', { name: 'Copy' }));
  fireEvent.click(within(dialog).getByRole('button', { name: 'Open' }));
  expect(api.copy).toHaveBeenCalledWith('https://example.test/login?q=1');
  expect(api.openURL).toHaveBeenCalledWith('https://example.test/login?q=1');
  await act(async () => finish());
  expect(within(dialog).getByText('Completed')).toBeTruthy();
});

it('requires confirmation each time before submitting the destructive built-in', async () => {
  mount({ ...linkCmd, id: 'laravel:migrate:fresh', label: 'migrate:fresh --seed', mode: 'text', destructive: true });
  start();
  const warning = await screen.findByRole('dialog');
  expect(warning.textContent).toContain('drops all tables');
  await act(async () => { fireEvent.click(within(warning).getByRole('button', { name: 'Cancel' })); });
  expect(api.run).not.toHaveBeenCalled();
  start();
  fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Run migrate:fresh --seed' }));
  expect(await screen.findByText('Completed')).toBeTruthy();
  expect(api.run).toHaveBeenCalledWith('store', 'laravel:migrate:fresh', expect.any(String), true);
});

it('reports silent exits in a toast and routes interactive commands to the project terminal', async () => {
  api.run.mockRejectedValueOnce(new Error('exit code 7'));
  mount({ ...linkCmd, mode: 'silent' });
  await act(async () => start());
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(api.flash).toHaveBeenCalledWith(expect.stringContaining('exit code 7'));
  cleanup();
  mount({ ...linkCmd, mode: 'terminal' }); start();
  expect(api.terminal).toHaveBeenCalledWith('store', linkCmd.command);
  expect(api.run).toHaveBeenCalledTimes(1);
});

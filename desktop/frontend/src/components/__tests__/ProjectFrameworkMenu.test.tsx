// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { I18nProvider } from '../../lib/i18n';
import ProjectFrameworkMenu from '../ProjectFrameworkMenu';
import type { FrameworkCommand } from '../../frameworkCommands/FrameworkCommands';

const bridge = vi.hoisted(() => ({
  DeleteFrameworkCommand: vi.fn(), SaveFrameworkCommand: vi.fn(), SetFrameworkCommandPinned: vi.fn(),
}));
const context = vi.hoisted(() => ({
  catalog: {} as Record<string, FrameworkCommand[]>, run: vi.fn(), refresh: vi.fn(),
}));
vi.mock('../../../wailsjs/go/main/App', () => ({
  GetLanguage: async () => 'en', GetLanguageOverrides: async () => ({ catalogues: {}, rejected: [] }), ...bridge,
}));
vi.mock('../../../wailsjs/runtime', () => ({ EventsOn: () => () => {} }));
vi.mock('../../frameworkCommands/FrameworkCommands', () => ({ useFrameworkCommands: () => context }));

const task = (id: string, extra: Partial<FrameworkCommand> = {}): FrameworkCommand => ({
  id, label: id, command: `php artisan ${id}`, mode: 'text', pinned: false, custom: false, destructive: false, ...extra,
});
const mount = () => {
  const selectRow = vi.fn();
  render(<I18nProvider><div onClick={selectRow}><ProjectFrameworkMenu project="site" /></div></I18nProvider>);
  return selectRow;
};
const open = () => fireEvent.click(screen.getByRole('button', { name: 'Commands for site' }));
const ready = () => screen.findByRole('button', { name: 'Add custom command' });
const button = (name: string) => screen.getByRole('button', { name });
beforeEach(() => {
  Object.values(bridge).forEach(mock => mock.mockReset().mockResolvedValue(undefined));
  context.run.mockReset();
  context.refresh.mockReset().mockResolvedValue(undefined);
  context.catalog = { site: [task('migrate'), task('build', { pinned: true })], another: [task('another-only')] };
});
afterEach(cleanup);

describe('project row commands', () => {
  it('runs pins and project commands through the shared executor without selecting the row', async () => {
    const selectRow = mount();
    fireEvent.click(button('Run build'));
    open(); await ready();
    expect(screen.queryByRole('button', { name: 'Run another-only' })).toBeNull();
    const menu = screen.getByRole('group', { name: 'Commands for site' });
    expect(document.activeElement).toBe(within(menu).getByRole('button', { name: 'Run migrate' }));
    fireEvent.click(within(menu).getByRole('button', { name: 'Run migrate' }));
    expect(context.run.mock.calls).toEqual([['site', context.catalog.site[1]], ['site', context.catalog.site[0]]]);
    expect(screen.queryByRole('group', { name: 'Commands for site' })).toBeNull();
    expect(document.activeElement).toBe(button('Commands for site'));
    expect(selectRow).not.toHaveBeenCalled();
  });

  it('enforces the two-pin limit, permits unpinning, and restores trigger focus on Escape', async () => {
    context.catalog.site = [task('first', { pinned: true }), task('second', { pinned: true }), task('last')];
    mount(); open(); await ready();
    expect(button('Pin last').hasAttribute('disabled')).toBe(true);
    fireEvent.click(button('Unpin first'));
    expect(bridge.SetFrameworkCommandPinned).toHaveBeenCalledWith('site', 'first', false);
    await waitFor(() => expect(context.refresh).toHaveBeenCalledTimes(2));
    fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
    expect(document.activeElement).toBe(button('Commands for site'));
    expect(screen.queryByRole('group', { name: 'Commands for site' })).toBeNull();
  });

  it('passes all custom fields and provides the four output modes even for an empty project', async () => {
    context.catalog.site = [];
    const selectRow = mount(); open(); await ready();
    fireEvent.click(button('Add custom command'));
    expect(button('Save').hasAttribute('disabled')).toBe(true);
    fireEvent.change(screen.getByLabelText('Label'), { target: { value: ' Open report ' } });
    fireEvent.change(screen.getByLabelText('Command'), { target: { value: ' php report.php ' } });
    const mode = screen.getByLabelText('Output') as HTMLSelectElement;
    expect([...mode.options].map(option => option.value)).toEqual(['text', 'silent', 'url', 'terminal']);
    fireEvent.change(mode, { target: { value: 'url' } });
    fireEvent.click(screen.getByLabelText('Ask before running'));
    fireEvent.click(button('Save'));
    expect(bridge.SaveFrameworkCommand).toHaveBeenCalledWith('site', '', 'Open report', 'php report.php', 'url', true);
    await waitFor(() => expect(context.refresh).toHaveBeenCalledTimes(2));
    expect(selectRow).not.toHaveBeenCalled();
    expect(context.run).not.toHaveBeenCalled();
  });

  it('keeps unsaved input on error, updates by ID and confirms before deleting a custom command', async () => {
    context.catalog.site = [task('custom-42', { label: 'Sweep', custom: true })];
    bridge.SaveFrameworkCommand.mockRejectedValueOnce(new Error('Read-only config'));
    mount(); open(); await ready();
    fireEvent.click(button('Edit Sweep'));
    fireEvent.change(screen.getByLabelText('Label'), { target: { value: 'Sweep cache' } });
    fireEvent.click(button('Save'));
    expect((await screen.findByRole('alert')).textContent).toContain('Read-only config');
    expect((screen.getByLabelText('Label') as HTMLInputElement).value).toBe('Sweep cache');
    fireEvent.click(button('Save'));
    await ready();
    expect(bridge.SaveFrameworkCommand).toHaveBeenLastCalledWith('site', 'custom-42', 'Sweep cache', 'php artisan custom-42', 'text', false);
    fireEvent.click(button('Delete Sweep'));
    fireEvent.click(button('Cancel'));
    expect(bridge.DeleteFrameworkCommand).not.toHaveBeenCalled();
    fireEvent.click(button('Delete Sweep'));
    fireEvent.click(button('Delete'));
    await waitFor(() => expect(context.refresh).toHaveBeenCalledTimes(3));
    expect(bridge.DeleteFrameworkCommand).toHaveBeenCalledWith('site', 'custom-42');
  });

  it('reloads a changed manifest on open and recovers visibly from a read failure without running a stale pin', async () => {
    context.refresh.mockRejectedValueOnce(new Error('Cannot read project manifest'));
    mount(); open();
    expect((await screen.findByRole('alert')).textContent).toContain('Cannot read project manifest');
    expect(screen.queryByRole('button', { name: 'Run migrate' })).toBeNull();
    expect(button('Run build').hasAttribute('disabled')).toBe(true);
    fireEvent.click(button('Run build'));
    expect(context.run).not.toHaveBeenCalled();
    context.refresh.mockImplementationOnce(async () => { context.catalog.site = [task('dev')]; });
    fireEvent.click(button('Try again'));
    await ready();
    expect(button('Run dev')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    fireEvent.click(button('Close'));
    context.refresh.mockImplementationOnce(async () => { context.catalog.site = [task('lint')]; });
    open(); await ready();
    expect(button('Run lint')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Run dev' })).toBeNull();
  });

  it('retries only the catalogue read if a saved command cannot immediately be reloaded', async () => {
    mount(); open(); await ready();
    fireEvent.click(button('Add custom command'));
    fireEvent.change(screen.getByLabelText('Label'), { target: { value: 'Demo' } });
    fireEvent.change(screen.getByLabelText('Command'), { target: { value: 'echo demo' } });
    context.refresh.mockRejectedValueOnce(new Error('Catalogue busy'));
    fireEvent.click(button('Save'));
    expect((await screen.findByRole('alert')).textContent).toContain('Catalogue busy');
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull();
    context.refresh.mockImplementationOnce(async () => { context.catalog.site = [task('Demo', { custom: true })]; });
    fireEvent.click(button('Try again'));
    await ready();
    expect(button('Run Demo')).toBeTruthy();
    expect(bridge.SaveFrameworkCommand).toHaveBeenCalledTimes(1);
  });
});

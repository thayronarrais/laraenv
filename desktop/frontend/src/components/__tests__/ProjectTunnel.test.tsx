// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import ProjectTunnel from '../ProjectTunnel';
import { I18nProvider } from '../../lib/i18n';

const api = vi.hoisted(() => ({ get: vi.fn(), start: vi.fn(), stop: vi.fn() }));
vi.mock('../../../wailsjs/go/main/App', () => ({
  GetLanguage: async () => 'en', SetLanguage: async () => {},
  GetProjectTunnel: api.get, StartProjectTunnel: api.start, StopProjectTunnel: api.stop,
}));
vi.mock('../../../wailsjs/runtime', () => ({ EventsOn: () => () => {} }));

const url = 'https://demo-testing.trycloudflare.com';
const stopped = { state: 'stopped', url: '', error: '' };
const starting = { ...stopped, state: 'starting' };
const running = { state: 'running', url, error: '' };
const copy = vi.fn();
const panel = (projectName: string) => <I18nProvider><ProjectTunnel key={projectName} projectName={projectName} onCopy={copy} /></I18nProvider>;

beforeEach(() => {
  vi.useFakeTimers();
  vi.resetAllMocks();
  api.get.mockResolvedValue(stopped);
  api.start.mockResolvedValue(starting);
  api.stop.mockResolvedValue(stopped);
});
afterEach(() => { cleanup(); vi.useRealTimers(); });

describe('project tunnel', () => {
  it('creates and copies a public link and ignores a pending poll after stop', async () => {
    await act(async () => { render(panel('first')); });
    expect(api.start).not.toHaveBeenCalled();
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Create public link' })); });
    expect(api.start).toHaveBeenCalledWith('first');
    expect(screen.getByRole('status').textContent).toContain('Connecting');
    expect(screen.queryByRole('button', { name: 'Copy link' })).toBeNull();
    api.get.mockResolvedValueOnce(running);
    await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
    expect((screen.getByRole('textbox', { name: 'Public project URL' }) as HTMLInputElement).value).toBe(url);
    fireEvent.click(screen.getByRole('button', { name: 'Copy link' }));
    expect(copy).toHaveBeenCalledWith(url);

    let finishPoll!: (result: typeof running) => void;
    api.get.mockImplementationOnce(() => new Promise(resolve => { finishPoll = resolve; }));
    await act(async () => { await vi.advanceTimersByTimeAsync(3000); });
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Stop tunnel' })); });
    expect(api.stop).toHaveBeenCalledWith('first');
    await act(async () => { finishPoll(running); await vi.advanceTimersByTimeAsync(3000); });
    expect(screen.queryByRole('textbox')).toBeNull();
    expect(screen.getByRole('button', { name: 'Create public link' })).toBeTruthy();
    expect(api.get).toHaveBeenCalledTimes(3);
  });

  it('keeps an in-flight start scoped to the original project and restores its status on return', async () => {
    let finishStart!: (result: typeof running) => void;
    api.start.mockImplementationOnce(() => new Promise(resolve => { finishStart = resolve; }));
    const view = render(panel('first'));
    await act(async () => {});
    fireEvent.click(screen.getByRole('button', { name: 'Create public link' }));
    expect(screen.getByRole('button', { name: 'Create public link' }).hasAttribute('disabled')).toBe(true);
    await act(async () => { view.rerender(panel('second')); });
    await act(async () => { finishStart(running); await vi.advanceTimersByTimeAsync(3000); });
    expect(api.get.mock.calls).toEqual([['first'], ['second']]);
    expect(screen.queryByRole('textbox')).toBeNull();
    api.get.mockResolvedValueOnce(running);
    await act(async () => { view.rerender(panel('first')); });
    expect((screen.getByRole('textbox') as HTMLInputElement).value).toBe(url);
    expect(api.stop).not.toHaveBeenCalled();
  });

  it('can stop while connecting and retry after a connector failure', async () => {
    api.get.mockResolvedValueOnce(starting);
    await act(async () => { render(panel('first')); });
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Stop tunnel' })); });
    expect(api.stop).toHaveBeenCalledOnce();
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Create public link' })); });
    api.get.mockResolvedValueOnce({ ...stopped, state: 'error', error: 'Connection timed out' });
    await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
    expect(screen.getByRole('alert').textContent).toContain('Connection timed out');
    expect(screen.queryByRole('textbox')).toBeNull();
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Create public link' })); });
    expect(api.start).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole('alert')).toBeNull();
  });
});

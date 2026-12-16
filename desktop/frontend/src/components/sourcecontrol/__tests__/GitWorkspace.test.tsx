// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { SourceControlPanel } from '../SourceControlPanel';
import type { GitLayer, SourceControlController } from '../types';
import { entry, snapshot } from './uiFixtures';

vi.mock('../../../lib/i18n', () => ({ useT: () => (key: string) => key }));
afterEach(cleanup);

const folder = 'public/assets/themes/politica/imgbase';
const board = `${folder}/board.js`;
const other = 'resources/js/board.js';

function controller(): SourceControlController {
  const checkout = snapshot();
  checkout.entries = [
    entry('mixed', board),
    { ...entry('sibling', `${folder}/pieces.js`), indexCode: '.', canUnstage: false },
    { ...entry('other', other), indexCode: '.', canUnstage: false },
    { ...entry('staged', 'docs/notes.md'), worktreeCode: '.', canStage: false },
    { ...entry('blocked', `${folder}/locked.js`), indexCode: '.', canStage: false, canUnstage: false },
  ];
  return {
    snapshot: checkout, loading: false, error: null, query: '', message: 'Review changes',
    selectedIndexIds: [], selectedWorktreeIds: [], operations: [],
    refresh: vi.fn(), setQuery: vi.fn(), setMessage: vi.fn(), select: vi.fn(),
    stage: vi.fn(), unstage: vi.fn(), commit: vi.fn(), push: vi.fn(), pull: vi.fn(), cancelOperation: vi.fn(),
  };
}

const reviewSlot = vi.fn<(node: HTMLDivElement | null) => void>();
const group = (layer: GitLayer) => within(screen.getByRole('group', { name: `git.${layer}` }));
const button = (name: string) => screen.getByRole('button', { name });
const checked = (layer: GitLayer, path: string) =>
  (screen.getByRole('checkbox', { name: `git.select.${layer} ${path}` }) as HTMLInputElement).checked;

it('reserves the initial workspace for unstaged files while the compact panel still shows both layers', () => {
  const c = controller();
  const view = render(<SourceControlPanel controller={c} reviewSlot={reviewSlot} reviewing={false} />);
  expect(button('git.index').getAttribute('aria-expanded')).toBe('false');
  expect(button('git.worktree').getAttribute('aria-expanded')).toBe('true');
  expect(group('index').queryByRole('checkbox', { name: `git.select.index ${board}` })).toBeNull();
  expect(checked('worktree', board)).toBe(false);

  view.unmount();
  render(<SourceControlPanel controller={c} />);
  expect(button('git.index').getAttribute('aria-expanded')).toBe('true');
  expect(checked('index', board)).toBe(false);
  expect(checked('worktree', board)).toBe(false);
});

it('compresses unbranched folders and keeps exact selections when switching to a flat list and back', () => {
  const c = controller();
  c.selectedWorktreeIds = ['mixed'];
  render(<SourceControlPanel controller={c} reviewSlot={reviewSlot} reviewing={false} />);
  const tree = () => group('worktree');
  expect(tree().queryByRole('button', { name: 'public' })).toBeNull();
  expect(tree().queryByRole('button', { name: 'public/assets' })).toBeNull();
  fireEvent.click(tree().getByRole('checkbox', { name: `git.selectFolder ${folder}` }));
  expect(c.select).toHaveBeenCalledExactlyOnceWith('worktree', ['mixed', 'sibling'], true);
  fireEvent.click(tree().getByRole('button', { name: folder }));
  expect(tree().queryByRole('checkbox', { name: `git.select.worktree ${board}` })).toBeNull();

  fireEvent.click(button('git.listView'));
  expect(tree().queryByRole('button', { name: folder })).toBeNull();
  expect(checked('worktree', board)).toBe(true);
  expect(checked('worktree', other)).toBe(false);
  fireEvent.click(button('git.treeView'));
  expect(tree().getByRole('button', { name: folder })).toBeTruthy();
  expect(c.stage).not.toHaveBeenCalled();
});

it('reviews the correct layer of a partially staged file without changing either selection', () => {
  const c = controller();
  const s = c.snapshot!;
  const onOpenReview = vi.fn();
  const props = { controller: c, onOpenReview, reviewSlot: vi.fn() };
  const view = render(<SourceControlPanel {...props} reviewing={false} />);
  const review = (layer: GitLayer) => fireEvent.click(group(layer).getByRole('button', { name: `git.review ${board}` }));
  review('worktree');
  expect(onOpenReview).toHaveBeenCalledExactlyOnceWith(s.repository, expect.objectContaining({ snapshotRevision: 's1' }),
    'mixed', 'worktree', { label: s.root.label, path: s.root.path });

  c.snapshot = { ...s, snapshotRevision: 's2' };
  view.rerender(<SourceControlPanel {...props} reviewing activeReview={{ entryId: 'mixed', layer: 'worktree', repositoryKey: s.repository.repositoryKey }} />);
  expect(props.reviewSlot).toHaveBeenCalledWith(expect.any(HTMLDivElement));
  fireEvent.click(button('git.index'));
  review('index');
  expect(onOpenReview).toHaveBeenLastCalledWith(s.repository, expect.objectContaining({ snapshotRevision: 's2' }),
    'mixed', 'index', { label: s.root.label, path: s.root.path });
  expect(c.select).not.toHaveBeenCalled();
  expect(c.stage).not.toHaveBeenCalled();
  expect(c.unstage).not.toHaveBeenCalled();
});

it('keeps hidden selections explicit while restricting filter selection to eligible matches in each layer', () => {
  const c = controller();
  c.selectedWorktreeIds = ['mixed', 'other'];
  c.selectedIndexIds = ['staged'];
  c.query = 'politica';
  render(<SourceControlPanel controller={c} reviewSlot={reviewSlot} reviewing={false} />);
  expect(checked('worktree', board)).toBe(true);
  expect(screen.queryByRole('checkbox', { name: `git.select.worktree ${other}` })).toBeNull();
  fireEvent.click(group('worktree').getByRole('checkbox', { name: 'git.selectMatches' }));
  expect(c.select).toHaveBeenCalledExactlyOnceWith('worktree', ['mixed', 'sibling'], true);
  expect(c.stage).not.toHaveBeenCalled();

  fireEvent.click(button('git.stageSelected'));
  expect(c.stage).toHaveBeenCalledExactlyOnceWith(['mixed', 'other']);
  expect(c.unstage).not.toHaveBeenCalled();
  fireEvent.click(button('git.unstageSelected'));
  expect(c.unstage).toHaveBeenCalledExactlyOnceWith(['staged']);
  expect(c.commit).not.toHaveBeenCalled();
});

it('commits the whole index regardless of filter and checkbox state without staging or pushing', () => {
  const c = controller();
  c.query = 'resources';
  c.selectedWorktreeIds = ['other'];
  c.selectedIndexIds = ['mixed'];
  render(<SourceControlPanel controller={c} reviewSlot={reviewSlot} reviewing={false} />);
  expect(screen.queryByRole('checkbox', { name: `git.select.index ${board}` })).toBeNull();
  expect(screen.queryByText('git.wholeIndex') ?? screen.queryByTitle('git.wholeIndex')).toBeTruthy();
  fireEvent.click(button('git.commitStaged'));
  expect(c.commit).toHaveBeenCalledExactlyOnceWith();
  expect(c.stage).not.toHaveBeenCalled();
  expect(c.unstage).not.toHaveBeenCalled();
  expect(c.push).not.toHaveBeenCalled();
});

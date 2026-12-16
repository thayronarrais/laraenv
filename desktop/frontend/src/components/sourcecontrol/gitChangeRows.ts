import { inLayer, selectable, type GitEntry, type GitLayer } from './types';

export type GitTreeCollapse = Record<string, boolean>;
type Directory = {
  name: string; path: string; count: number; ids: string[];
  folders: Map<string, Directory>; files: GitEntry[];
};
export type ChangeRow = { depth: number } & (
  { folder: Directory; expanded: boolean } | { entry: GitEntry }
);
export const displayPath = (entry: GitEntry) => entry.displayPath || entry.relativePath;
const directory = (name = '', path = ''): Directory => ({ name, path, count: 0, ids: [], folders: new Map(), files: [] });
const compare = (a: string, b: string) => a.toLowerCase().localeCompare(b.toLowerCase()) || a.localeCompare(b);

// Keep action IDs in snapshot order, independent of how the user sorts,
// expands or scrolls the display. Blocked entries remain visible for review.
export function buildChanges(entries: GitEntry[], layer: GitLayer, query: string) {
  const root = directory();
  const eligible: string[] = [];
  let total = 0;
  for (const entry of entries) {
    if (!inLayer(entry, layer)) continue;
    total++;
    const allowed = selectable(entry, layer);
    if (allowed) eligible.push(entry.id);
    const path = displayPath(entry);
    if (query && !`${path} ${entry.originalPath}`.toLocaleLowerCase().includes(query)) continue;
    let node = root;
    if (allowed) node.ids.push(entry.id);
    const parts = path.split('/');
    parts.pop();
    for (const name of parts) {
      if (!node.folders.has(name)) node.folders.set(name, directory(name, node.path ? node.path + '/' + name : name));
      node = node.folders.get(name)!;
      node.count++;
      if (allowed) node.ids.push(entry.id);
    }
    node.files.push(entry);
  }
  function sort(node: Directory) {
    node.folders = new Map([...node.folders].sort(([a], [b]) => compare(a, b)));
    node.files.sort((a, b) => compare(displayPath(a), displayPath(b)));
    node.folders.forEach(sort);
  }
  sort(root);
  return { root, eligible, total };
}

export type GitLayout = 'compact' | 'tree' | 'list';

export function expandedRows(root: Directory, collapsed: GitTreeCollapse, searching: boolean, layout: GitLayout = 'compact') {
  const rows: ChangeRow[] = [];
  function visit(node: Directory, depth: number) {
    for (const child of node.folders.values()) {
      if (layout === 'list') { visit(child, 0); continue; }
      let folder = child;
      if (layout === 'tree') {
        while (!folder.files.length && folder.folders.size === 1) folder = folder.folders.values().next().value!;
        // The last directory owns exactly the same selectable paths as the first.
        if (folder !== child) folder = { ...folder, name: folder.path.slice(child.path.length - child.name.length).split('/').join(' / ') };
      }
      const expanded = searching || collapsed[folder.path] !== true;
      rows.push({ folder, depth, expanded });
      if (expanded) visit(folder, depth + 1);
    }
    for (const entry of node.files) rows.push({ entry, depth });
  }
  if (searching || collapsed[''] !== true) visit(root, 0);
  if (layout === 'list') rows.sort((a, b) => {
    if (!('entry' in a) || !('entry' in b)) return 0;
    const ap = displayPath(a.entry), bp = displayPath(b.entry);
    return compare(ap.slice(ap.lastIndexOf('/') + 1), bp.slice(bp.lastIndexOf('/') + 1)) || compare(ap, bp);
  });
  return rows;
}

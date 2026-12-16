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

export function expandedRows(root: Directory, collapsed: GitTreeCollapse, searching: boolean) {
  const rows: ChangeRow[] = [];
  function visit(node: Directory, depth: number) {
    for (const folder of node.folders.values()) {
      const expanded = searching || collapsed[folder.path] !== true;
      rows.push({ folder, depth, expanded });
      if (expanded) visit(folder, depth + 1);
    }
    for (const entry of node.files) rows.push({ entry, depth });
  }
  if (searching || collapsed[''] !== true) visit(root, 0);
  return rows;
}

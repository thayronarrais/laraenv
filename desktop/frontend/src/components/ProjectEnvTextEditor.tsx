import { useRef } from 'react';
import Editor, { type OnMount } from '@monaco-editor/react';
import type { editor } from 'monaco-editor';

// Monaco's model uses one line ending throughout a document. Track the actual
// separator at each line boundary separately, including across undo/redo.
const newline = /\r\n|\r|\n/g;
const crlf = 'W';
function separatorsOf(text: string) {
  return (text.match(newline) ?? []).map(separator => separator === '\r\n' ? crlf : separator).join('');
}

function editSeparators(separators: string, changes: readonly editor.IModelContentChange[]) {
  // Monaco supplies changes from the end of the document towards the start,
  // so earlier line numbers stay valid even when a later edit inserts lines.
  for (const { range, text } of changes) {
    const start = range.startLineNumber - 1;
    const end = range.endLineNumber - 1;
    const inserted = text.match(newline)?.length ?? 0;
    const removed = end - start;
    if (inserted === removed) continue;
    const local = separators[start] ?? separators[start - 1] ?? '\n';
    const replacement = separators.slice(start, start + Math.min(inserted, removed))
      + local.repeat(Math.max(0, inserted - removed));
    separators = separators.slice(0, start) + replacement + separators.slice(end);
  }
  return separators;
}

type Props = { name: string; draft: string; readOnly: boolean; onEdit(raw: string): void };

export default function ProjectEnvTextEditor({ name, draft, readOnly, onEdit }: Props) {
  const model = useRef<editor.ITextModel | null>(null);
  const endings = useRef('');
  const versions = useRef(new Map<number, string>());
  const onMount: OnMount = (instance, monaco) => {
    model.current = instance.getModel();
    if (!model.current) return;
    model.current.setEOL(monaco.editor.EndOfLineSequence.LF);
    endings.current = separatorsOf(draft);
    versions.current.set(model.current.getAlternativeVersionId(), endings.current);
  };

  const bom = draft.startsWith('\uFEFF') ? '\uFEFF' : '';
  return <Editor height="100%" language="ini" theme="vs-dark" value={draft.slice(bom.length).replace(newline, '\n')} saveViewState={false}
    options={{ readOnly, ariaLabel: name, automaticLayout: true, minimap: { enabled: false }, wordWrap: 'on', scrollBeyondLastLine: false }}
    onMount={onMount}
    onChange={(value, event) => {
      if (readOnly || !model.current || value === undefined) return;
      const version = model.current.getAlternativeVersionId();
      const previous = (event.isUndoing || event.isRedoing) ? versions.current.get(version) : undefined;
      endings.current = previous ?? editSeparators(endings.current, event.changes);
      versions.current.set(version, endings.current);
      let index = 0;
      const raw = value.replace(newline, () => {
        const marker = endings.current[index++];
        return marker === crlf ? '\r\n' : marker ?? '\n';
      });
      onEdit(bom + raw);
    }} />;
}

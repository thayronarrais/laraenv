import { useEffect, useRef } from 'react';
import { OpenURL } from '../../wailsjs/go/main/App';
import { ClipboardSetText } from '../../wailsjs/runtime';
import { useT } from '../lib/i18n';

export type OutputState = {
  runID: string; project: string; label: string; mode: string;
  status: 'running' | 'done' | 'failed'; text: string; stdout: string; error: string;
};

function outputLinks(stdout: string) {
  const links = new Set<string>();
  for (const match of stdout.matchAll(/https?:\/\/[^\s<>"'\x00-\x1f]+/gi)) {
    let candidate = match[0];
    while (candidate.endsWith(')') && candidate.split(')').length > candidate.split('(').length) candidate = candidate.slice(0, -1);
    try {
      if (new URL(candidate).hostname) links.add(candidate);
    } catch { /* An incomplete address is ordinary command output. */ }
  }
  return [...links];
}

export function FrameworkOutput({ output, flash, onClose }: {
  output: OutputState; flash: (message: string) => void; onClose: () => void;
}) {
  const t = useT();
  const dialog = useRef<HTMLDialogElement>(null);
  const log = useRef<HTMLPreElement>(null);
  const follow = useRef(true);
  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => { element?.close(); };
  }, []);
  useEffect(() => {
    if (log.current && follow.current) log.current.scrollTop = log.current.scrollHeight;
  }, [output.text]);
  // A URL may span two output chunks. Offer it as soon as stdout supplies a delimiter.
  const complete = output.status === 'running' ? output.stdout.replace(/\S+$/, '') : output.stdout;
  const links = output.mode === 'url' ? outputLinks(complete) : [];
  const copy = async (url: string) => {
    try {
      if (await ClipboardSetText(url) === false) throw new Error(t('projects.framework.copyFailed'));
      flash(t('projects.framework.copied'));
    } catch (error) { flash(String(error)); }
  };
  return <dialog ref={dialog} data-framework-output aria-labelledby="framework-output-title"
    className="modal-card m-auto w-[640px] max-w-[94vw] max-h-[85vh] overflow-auto p-5 text-white backdrop:bg-black/65"
    onCancel={event => { event.preventDefault(); onClose(); }}>
    <header className="flex items-start justify-between gap-4">
      <div className="min-w-0">
        <h2 id="framework-output-title" className="break-words font-semibold">{output.label}</h2>
        <p className="text-xs text-white/65">{output.project}</p>
      </div>
      <button type="button" className="btn-ghost" onClick={onClose}>{t('common.close')}</button>
    </header>
    <p role="status" className="my-3 text-xs text-white/75">{t(output.status === 'running' ? 'projects.framework.running'
      : output.status === 'failed' ? 'projects.framework.failure' : 'projects.framework.done')}</p>
    {output.text && <pre ref={log} className="max-h-[42vh] overflow-auto whitespace-pre-wrap break-words rounded bg-black/40 p-3 text-xs"
      onScroll={event => { const el = event.currentTarget; follow.current = el.scrollHeight - el.scrollTop - el.clientHeight < 16; }}>
      {output.text}</pre>}
    {output.error && <p role="alert" className="mt-2 whitespace-pre-wrap break-words text-xs text-red-300">{output.error}</p>}
    {links.map(url => <div key={url} className="mt-3 flex items-center gap-2 text-xs">
      <span className="min-w-0 flex-1 select-text break-all">{url}</span>
      <button type="button" className="btn-ghost" onClick={() => void copy(url)}>{t('projects.framework.copy')}</button>
      <button type="button" className="btn-ghost" onClick={() => void OpenURL(url).catch(error => flash(String(error)))}>{t('projects.framework.open')}</button>
    </div>)}
    {output.mode === 'url' && output.status === 'done' && !links.length && <p className="mt-2 text-xs text-white/60">{t('projects.framework.noLinks')}</p>}
  </dialog>;
}

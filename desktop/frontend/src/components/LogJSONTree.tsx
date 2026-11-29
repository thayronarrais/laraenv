import { useState } from 'react';

// Numbers arrive as text to preserve large IDs and decimal spelling exactly.
export type LogJSONValue = {
  kind: string;
  name?: string;
  text?: string;
  children?: LogJSONValue[];
};

export function logJSONSearch(value?: LogJSONValue): string {
  return value ? [value.name, value.text, ...(value.children ?? []).map(logJSONSearch)].join('\n') : '';
}

export default function LogJSONTree({ value, label, onInspect }: { value: LogJSONValue; label: string; onInspect(): void }) {
  const [expanded, setExpanded] = useState(false);
  const container = value.kind === 'object' || value.kind === 'array';
  const children = value.children ?? [];
  if (!container) return <div className="app-log-json-leaf">
    <span className="app-log-json-key">{label}</span><span aria-hidden="true">: </span>
    <span className="app-log-json-value" data-kind={value.kind}>{value.kind === 'string' ? JSON.stringify(value.text ?? '') : value.text ?? 'null'}</span>
  </div>;
  return <details className="app-log-json" onToggle={event => {
    if (event.target !== event.currentTarget) return;
    setExpanded(event.currentTarget.open);
    if (event.currentTarget.open) onInspect();
  }}>
    <summary><span className="app-log-json-key">{label}</span> <span className="app-log-json-count">{value.kind === 'array' ? `[${children.length}]` : `{${children.length}}`}</span></summary>
    {expanded && <div className="app-log-json-children">
      {children.length === 0 ? <span className="app-log-json-count">{value.kind === 'array' ? '[]' : '{}'}</span>
        : children.map(child => <LogJSONTree key={child.name} value={child}
          label={value.kind === 'array' ? `[${child.name}]` : JSON.stringify(child.name ?? '')} onInspect={onInspect} />)}
    </div>}
  </details>;
}

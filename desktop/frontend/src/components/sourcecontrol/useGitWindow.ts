import { useLayoutEffect, useRef, useState } from 'react';

const rowHeight = 28;
const overscan = 12;

/** Both Git sections share a scrollbar and either one can be collapsed. */
export function useGitWindow(count: number) {
  const list = useRef<HTMLUListElement>(null);
  const [range, setRange] = useState({ start: 0, end: 40 });
  const windowed = count > 200;
  useLayoutEffect(() => {
    const node = list.current;
    const scroll = node?.closest('.git-changes-scroll');
    if (!windowed || !node || !scroll) return;
    const update = () => {
      const offset = scroll.getBoundingClientRect().top - node.getBoundingClientRect().top;
      const start = Math.min(count, Math.max(0, Math.floor(offset / rowHeight) - overscan));
      const end = Math.max(start, Math.min(count, Math.ceil((offset + scroll.clientHeight) / rowHeight) + overscan));
      setRange(old => old.start === start && old.end === end ? old : { start, end });
    };
    update();
    scroll.addEventListener('scroll', update, { passive: true });
    const observer = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(update) : null;
    observer?.observe(scroll);
    for (const section of Array.from(scroll.children)) observer?.observe(section);
    return () => { observer?.disconnect(); scroll.removeEventListener('scroll', update); };
  }, [windowed, count]);
  const start = windowed ? Math.min(count, range.start) : 0;
  const end = windowed ? Math.min(count, range.end) : count;
  return { list, start, end, style: { paddingTop: start * rowHeight, paddingBottom: (count - end) * rowHeight } };
}

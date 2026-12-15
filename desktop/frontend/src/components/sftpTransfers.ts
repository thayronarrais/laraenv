import { SFTPCancel, SFTPDownload, SFTPUpload } from "../../wailsjs/go/main/App";
import { EventsOn } from "../../wailsjs/runtime";

type TransferRequest = {
  termId: string;
  hostLabel: string;
  direction: "upload" | "download";
  label: string;
  source: string;
  destination: string;
  destinationDir: string;
};

type Progress = {
  bytes: number;
  total: number;
  current: string;
  done: boolean;
  cancelled?: boolean;
  error?: string;
};

export type Transfer = TransferRequest & Progress & { opId: string };

// One registry per terminal workspace. Only the title bar and transfer list
// subscribe to progress, so a busy copy doesn't re-render the terminal canvas.
export function createSFTPTransfers() {
  let transfers: Transfer[] = [];
  let counter = 0;
  const listeners = new Set<() => void>();
  const finishListeners = new Set<(transfer: Transfer) => void>();
  const subscriptions = new Map<string, () => void>();

  function publish(next: Transfer[]) {
    transfers = next;
    listeners.forEach(listener => listener());
  }

  async function start(request: TransferRequest) {
    const { termId, direction, source, destination } = request;
    const opId = `sftp-op-${termId}-${Date.now()}-${++counter}`;
    let transfer: Transfer = { ...request, opId, bytes: 0, total: -1, current: "", done: false };
    publish([...transfers, transfer]);

    function update(progress: Partial<Progress>) {
      if (!subscriptions.has(opId)) return;
      transfer = { ...transfer, ...progress };
      if (transfer.done) {
        subscriptions.get(opId)?.();
        subscriptions.delete(opId);
      }
      publish(transfers.map(item => item.opId === opId ? transfer : item));
      if (transfer.done) finishListeners.forEach(listener => listener(transfer));
    }

    // The bridge only acknowledges dispatch. Even the final event can arrive
    // before that promise resolves, so listen first and wait for done.
    subscriptions.set(opId, EventsOn(`sftp:progress:${opId}`, update));
    try {
      const run = direction === "upload" ? SFTPUpload : SFTPDownload;
      await run(termId, opId, source, destination);
    } catch (error) {
      update({ done: true, error: error instanceof Error ? error.message : String(error) });
    }
  }

  return {
    start,
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
    getSnapshot: () => transfers,
    onFinish(listener: (transfer: Transfer) => void) {
      finishListeners.add(listener);
      return () => { finishListeners.delete(listener); };
    },
    hasActive: (termId: string) => transfers.some(item => item.termId === termId && !item.done),
    cancel: (opId: string) => SFTPCancel(opId),
    dismiss(opId?: string) {
      publish(transfers.filter(item => !item.done || (opId !== undefined && item.opId !== opId)));
    },
    dispose() {
      subscriptions.forEach(unsubscribe => unsubscribe());
      subscriptions.clear();
    },
  };
}

export type SFTPTransfers = ReturnType<typeof createSFTPTransfers>;

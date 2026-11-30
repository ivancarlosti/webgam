// Live GAM output over Server-Sent Events.
//
// The server always starts with a `snapshot` carrying the whole transcript, so a
// reconnect (or opening a finished run) renders the complete log; `chunk` events
// append and `end` closes the stream.
import { onBeforeUnmount, ref } from 'vue';

import { runs as runsApi } from '@/lib/api';
import type { Run, StreamEvent } from '@/types';

export function useRunStream() {
  const run = ref<Run | null>(null);
  const text = ref('');
  const connected = ref(false);
  let source: EventSource | null = null;

  function close(): void {
    if (source) {
      source.close();
      source = null;
    }
    connected.value = false;
  }

  function open(id: number, initial?: Run): void {
    close();
    text.value = '';
    run.value = initial ?? null;
    connected.value = true;
    const events = new EventSource(runsApi.streamHref(id));
    source = events;

    events.addEventListener('snapshot', (event) => {
      const payload = JSON.parse((event as MessageEvent<string>).data) as StreamEvent;
      text.value = payload.text ?? '';
      if (payload.run) {
        run.value = payload.run;
      }
    });
    events.addEventListener('chunk', (event) => {
      const payload = JSON.parse((event as MessageEvent<string>).data) as StreamEvent;
      text.value += payload.text ?? '';
    });
    events.addEventListener('state', (event) => {
      const payload = JSON.parse((event as MessageEvent<string>).data) as StreamEvent;
      if (payload.run) {
        run.value = payload.run;
      }
    });
    events.addEventListener('end', (event) => {
      const payload = JSON.parse((event as MessageEvent<string>).data) as StreamEvent;
      if (payload.run) {
        run.value = payload.run;
      }
      close();
    });
    events.onerror = () => {
      // EventSource retries on its own; the flag only tells the UI.
      connected.value = false;
    };
  }

  onBeforeUnmount(close);

  return { run, text, connected, open, close };
}

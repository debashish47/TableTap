import { useEffect, useRef, useState } from 'react';

export interface RealtimeEvent {
  version: number;
  type: string;
  occurred_at: string;
  data: Record<string, unknown>;
}

/**
 * Builds a same-origin ws:// or wss:// URL matching the current page protocol.
 */
export function buildWebSocketURL(
  path: string,
  loc: Pick<Location, 'protocol' | 'host'> = window.location,
): string {
  const scheme = loc.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${scheme}//${loc.host}${path}`;
}

/**
 * Connects to an authenticated TableTap WebSocket stream with exponential reconnect backoff.
 * Invokes onUpdate on incoming events AND on reconnect so REST state is always reconciled.
 */
export function useRealtimeSync(path: string, onUpdate: () => void): boolean {
  const [connected, setConnected] = useState(false);
  const onUpdateRef = useRef(onUpdate);
  onUpdateRef.current = onUpdate;

  useEffect(() => {
    if (typeof WebSocket === 'undefined') {
      return;
    }

    let cancelled = false;
    let ws: WebSocket | null = null;
    let retryTimer: number | undefined;
    let backoffMs = 1000;
    let hadDisconnected = false;

    const connect = () => {
      if (cancelled) {
        return;
      }
      try {
        ws = new WebSocket(buildWebSocketURL(path));
      } catch {
        setConnected(false);
        scheduleReconnect();
        return;
      }

      ws.onopen = () => {
        if (cancelled) {
          return;
        }
        setConnected(true);
        backoffMs = 1000;
        if (hadDisconnected) {
          hadDisconnected = false;
          // Reconcile authoritative state from REST after reconnect.
          onUpdateRef.current();
        }
      };

      ws.onmessage = (evt) => {
        if (cancelled) {
          return;
        }
        try {
          const parsed = JSON.parse(String(evt.data)) as Partial<RealtimeEvent>;
          if (parsed && typeof parsed.type === 'string' && parsed.version === 1) {
            onUpdateRef.current();
          }
        } catch {
          // Ignore malformed event payloads safely.
        }
      };

      ws.onclose = () => {
        if (cancelled) {
          return;
        }
        setConnected(false);
        hadDisconnected = true;
        scheduleReconnect();
      };

      ws.onerror = () => {
        ws?.close();
      };
    };

    const scheduleReconnect = () => {
      if (cancelled) {
        return;
      }
      retryTimer = window.setTimeout(connect, backoffMs);
      backoffMs = Math.min(15000, backoffMs * 2);
    };

    connect();

    return () => {
      cancelled = true;
      if (retryTimer !== undefined) {
        window.clearTimeout(retryTimer);
      }
      ws?.close();
    };
  }, [path]);

  return connected;
}

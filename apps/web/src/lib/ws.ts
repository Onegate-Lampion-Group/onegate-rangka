export interface WsEvent {
  workspace_id: string;
  project_id?: string;
  user_id?: string;
  type: string;
  payload: unknown;
}

export function connectWorkspaceWS(
  workspaceId: string,
  onEvent: (event: WsEvent) => void,
): () => void {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const url = `${proto}//${window.location.host}/api/v1/ws?workspace_id=${encodeURIComponent(workspaceId)}`;

  let closed = false;
  let ws: WebSocket | null = null;
  let timer: number | undefined;

  const connect = () => {
    if (closed) return;
    ws = new WebSocket(url);
    ws.onmessage = (msg) => {
      try {
        const parsed = JSON.parse(msg.data as string) as WsEvent;
        onEvent(parsed);
      } catch {
        // Ignore malformed frame
      }
    };
    ws.onclose = () => {
      if (!closed) {
        timer = window.setTimeout(connect, 3000);
      }
    };
  };

  connect();

  return () => {
    closed = true;
    if (timer !== undefined) window.clearTimeout(timer);
    ws?.close();
  };
}

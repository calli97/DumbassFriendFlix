import { ClientMessage, ServerMessage } from '../types/game.types';

export type SocketStatus = 'connecting' | 'open' | 'closed';

interface RoomSocketOptions {
  open: () => WebSocket;
  onMessage: (m: ServerMessage) => void;
  onStatus: (s: SocketStatus) => void;
  /** Runs before each retry; returning false gives up (the room is gone) */
  beforeRetry: () => Promise<boolean>;
}

const BASE_MS = 500;
const MAX_MS = 15_000;

/**
 * Room connection that reconnects on its own. Messages sent while offline are
 * dropped: the full state arrives again on reconnecting.
 */
export class RoomSocket {
  private ws: WebSocket | null = null;
  private attempt = 0;
  private timer: number | undefined;
  private stopped = false;

  constructor(private readonly options: RoomSocketOptions) {
    this.connect();
  }

  private connect() {
    this.options.onStatus('connecting');
    const ws = this.options.open();
    this.ws = ws;
    ws.onmessage = (event) => {
      if (this.ws !== ws) return;
      const message = JSON.parse(event.data) as ServerMessage;
      if (message.t === 'welcome') {
        this.attempt = 0;
        this.options.onStatus('open');
      }
      if (message.t === 'closed') this.stop();
      this.options.onMessage(message);
    };
    ws.onclose = () => {
      if (this.ws !== ws) return;
      this.ws = null;
      this.options.onStatus('closed');
      const wait = Math.min(MAX_MS, BASE_MS * 2 ** this.attempt++);
      this.timer = window.setTimeout(() => this.retry(), wait / 2 + (Math.random() * wait) / 2);
    };
  }

  private async retry() {
    this.timer = undefined;
    const goOn = await this.options.beforeRetry();
    if (this.stopped || this.ws) return;
    if (goOn) this.connect();
    else this.stop();
  }

  /** Retries right away, e.g. when coming back to the tab */
  retryNow() {
    if (this.timer === undefined) return;
    window.clearTimeout(this.timer);
    void this.retry();
  }

  /** False if there is no connection */
  send(message: ClientMessage): boolean {
    if (this.ws?.readyState !== WebSocket.OPEN) return false;
    this.ws.send(JSON.stringify(message));
    return true;
  }

  stop() {
    this.stopped = true;
    window.clearTimeout(this.timer);
    this.timer = undefined;
    const ws = this.ws;
    this.ws = null;
    ws?.close();
  }
}

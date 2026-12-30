import { GameStatus, Json, MoveError, OptionValues, Player } from '../types/game.types';

/** Mirrors games/sdk/protocol/src/iframe.ts */
const PROTOCOL = 'bg/1';
const MOVE_ID = /^[A-Za-z0-9_-]{1,64}$/;
const MAX_PENDING = 64;

export interface InitData {
  gameId: string;
  gameVersion: string;
  me: string | null;
  players: Player[];
  options: OptionValues;
  locale: string;
}

interface BridgeOptions {
  /** Window of the iframe: messages from anywhere else are ignored */
  frame: () => Window | null;
  /** Returns false if there is no connection */
  sendMove: (moveId: string, move: Json) => boolean;
  onReady: () => void;
  onResize: (height: number) => void;
  /** The game finished animating and shows the state `seq` */
  onShown: (seq: number) => void;
}

/**
 * Passes messages between the page and the game, which runs in a sandboxed
 * iframe with an opaque origin. That is why senders are told apart by window and
 * not by origin, which is always "null".
 */
export class GameBridge {
  private ready = false;
  private init: InitData | null = null;
  private state: { view: Json; status: GameStatus; seq: number } | null = null;
  private initSent = false;
  private sentSeq = -1;
  private pending = new Set<string>();

  constructor(private readonly options: BridgeOptions) {}

  handleEvent = (event: MessageEvent) => {
    const frame = this.options.frame();
    if (!frame || event.source !== frame) return;
    const m = event.data;
    if (typeof m !== 'object' || m === null || m.protocol !== PROTOCOL) return;

    switch (m.type) {
      case 'ready':
        // Also arrives if the iframe reloads: send everything again
        this.ready = true;
        this.pending.clear();
        this.options.onReady();
        this.resend();
        break;
      case 'move':
        if (this.ready && typeof m.moveId === 'string' && MOVE_ID.test(m.moveId) && 'move' in m) {
          this.move(m.moveId, m.move);
        }
        break;
      case 'resize':
        if (Number.isFinite(m.height) && m.height >= 0 && m.height <= 10_000) this.options.onResize(m.height);
        break;
      case 'shown':
        if (Number.isInteger(m.seq) && m.seq <= this.sentSeq) this.options.onShown(m.seq);
        break;
    }
  };

  private move(moveId: string, move: Json) {
    const reject = (code: string, message: string) =>
      this.post({ type: 'moveResult', moveId, ok: false, error: { code, message } });
    if (this.pending.size >= MAX_PENDING) reject('too_many', 'Too many moves waiting for an answer');
    else if (this.options.sendMove(moveId, move)) this.pending.add(moveId);
    else reject('offline', 'You are offline, try again');
  }

  setInit(init: InitData) {
    if (JSON.stringify(init) === JSON.stringify(this.init)) return;
    this.init = init;
    this.resend();
  }

  setState(view: Json, status: GameStatus, seq: number) {
    if (this.state && seq < this.state.seq) return;
    this.state = { view, status, seq };
    this.flush();
  }

  /** Only answers the moves this iframe sent, not the ones from another tab */
  moveResult(moveId: string, ok: boolean, error?: MoveError) {
    if (this.pending.delete(moveId)) this.post({ type: 'moveResult', moveId, ok, ...(error && { error }) });
  }

  /** The answers to these moves were lost with the connection */
  connectionLost() {
    for (const moveId of [...this.pending]) {
      this.moveResult(moveId, false, { code: 'offline', message: 'The connection was lost, try again' });
    }
  }

  private resend() {
    this.initSent = false;
    this.sentSeq = -1;
    this.flush();
  }

  private flush() {
    if (!this.ready || !this.init) return;
    if (!this.initSent) {
      this.post({ type: 'init', ...this.init });
      this.initSent = true;
    }
    // The same seq can come again with another view: a change of host
    if (this.state) {
      this.post({ type: 'state', ...this.state });
      this.sentSeq = this.state.seq;
    }
  }

  private post(message: Record<string, unknown>) {
    // An opaque origin admits no other target. It only carries what this player can see
    this.options.frame()?.postMessage({ protocol: PROTOCOL, ...message }, '*');
  }
}

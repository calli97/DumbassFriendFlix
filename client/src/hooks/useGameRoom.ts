import { useCallback, useEffect, useRef, useState } from 'react';
import { gamesApi } from '../api/games.api';
import { RoomSocket, SocketStatus } from '../games/roomSocket';
import { ClientMessage, MatchState, Member, MoveError, RoomState } from '../types/game.types';

export interface ChatLine {
  from: string;
  text: string;
  at: string;
}

export type MoveResultListener = (moveId: string, ok: boolean, error?: MoveError) => void;

const MAX_CHAT = 200;
const NOTICE_MS = 6000;

/** Live state of a room, over a socket that reconnects by itself. */
export function useGameRoom(roomId: string) {
  const [status, setStatus] = useState<SocketStatus>('connecting');
  const [gone, setGone] = useState(false);
  const [you, setYou] = useState<Member | null>(null);
  const [room, setRoom] = useState<RoomState | null>(null);
  const [match, setMatch] = useState<MatchState | null>(null);
  const [chat, setChat] = useState<ChatLine[]>([]);
  const [notice, setNotice] = useState('');
  const socket = useRef<RoomSocket | null>(null);
  const moveListeners = useRef(new Set<MoveResultListener>());

  useEffect(() => {
    setGone(false);
    setRoom(null);
    setMatch(null);

    const s = new RoomSocket({
      open: () => gamesApi.openSocket(roomId),
      onStatus: setStatus,
      beforeRetry: async () => {
        try {
          // An expired session is sent to the login page by the API client
          const rooms = await gamesApi.rooms();
          const exists = rooms.some((r) => r.id === roomId);
          if (!exists) setGone(true);
          return exists;
        } catch {
          return true; // the server is not answering: keep trying
        }
      },
      onMessage: (m) => {
        switch (m.t) {
          case 'welcome':
            setYou(m.you);
            setChat([]); // the latest messages come right after
            break;
          case 'room':
            setRoom(m.room);
            if (m.room.phase !== 'playing' && m.room.phase !== 'results') setMatch(null);
            break;
          case 'chat':
            setChat((lines) => [...lines.slice(1 - MAX_CHAT), { from: m.from, text: m.text, at: m.at }]);
            break;
          case 'match.state':
            setMatch({ match: m.match, me: m.me, view: m.view, status: m.status, seq: m.seq });
            break;
          case 'match.moveResult':
            moveListeners.current.forEach((listener) => listener(m.moveId, m.ok, m.error));
            break;
          case 'match.saved':
            setNotice(`${m.by} saved the game as "${m.name}"`);
            break;
          case 'error':
            setNotice(m.message);
            break;
          case 'closed':
            setGone(true);
            break;
        }
      },
    });
    socket.current = s;

    const retry = () => {
      if (document.visibilityState === 'visible') s.retryNow();
    };
    document.addEventListener('visibilitychange', retry);
    window.addEventListener('online', retry);
    return () => {
      document.removeEventListener('visibilitychange', retry);
      window.removeEventListener('online', retry);
      s.stop();
    };
  }, [roomId]);

  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(''), NOTICE_MS);
    return () => clearTimeout(timer);
  }, [notice]);

  const send = useCallback((m: ClientMessage) => socket.current?.send(m) ?? false, []);
  const onMoveResult = useCallback((listener: MoveResultListener) => {
    moveListeners.current.add(listener);
    return () => {
      moveListeners.current.delete(listener);
    };
  }, []);

  return { status, gone, you, room, match, chat, notice, send, onMoveResult };
}

export type GameRoom = ReturnType<typeof useGameRoom>;

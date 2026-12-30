import { useEffect, useMemo, useRef, useState } from 'react';
import { gamesApi } from '../../api/games.api';
import { GameBridge } from '../../games/gameBridge';
import { GameRoom } from '../../hooks/useGameRoom';
import { GameInfo, MatchState, RoomState } from '../../types/game.types';

interface GameFrameProps {
  r: GameRoom;
  room: RoomState;
  game: GameInfo;
  match: MatchState;
  onShown: (seq: number | null) => void;
}

/**
 * The game itself, in a sandboxed iframe that can't reach the session of the
 * platform. Mount it with the match as key: each match needs a fresh one.
 */
export function GameFrame({ r, room, game, match, onShown }: GameFrameProps) {
  const frame = useRef<HTMLIFrameElement>(null);
  const [height, setHeight] = useState<number | null>(null);
  const [loaded, setLoaded] = useState(false);
  const { send, onMoveResult, status } = r;

  const bridge = useMemo(
    () =>
      new GameBridge({
        frame: () => frame.current?.contentWindow ?? null,
        sendMove: (moveId, move) => send({ t: 'match.move', moveId, move }),
        onReady: () => setLoaded(true),
        onResize: (h) => setHeight(Math.max(120, h)),
        onShown,
      }),
    [send, onShown],
  );

  useEffect(() => {
    window.addEventListener('message', bridge.handleEvent);
    const off = onMoveResult((moveId, ok, error) => bridge.moveResult(moveId, ok, error));
    return () => {
      window.removeEventListener('message', bridge.handleEvent);
      off();
      onShown(null);
    };
  }, [bridge, onMoveResult, onShown]);

  useEffect(() => {
    if (status === 'closed') bridge.connectionLost();
  }, [bridge, status]);

  // A removed player is not told here: the game knows from its view, and a new
  // init would make it start over
  useEffect(() => {
    bridge.setInit({
      gameId: game.id,
      gameVersion: game.version,
      me: match.me,
      players: room.seats.map(({ userId: _userId, left: _left, ...player }) => player),
      options: room.options ?? {},
      locale: navigator.language || 'es-AR',
    });
    bridge.setState(match.view, match.status, match.seq);
  }, [bridge, game, room.seats, room.options, match]);

  return (
    <>
      {!loaded && <p className="text-sm text-slate-500">Loading the game…</p>}
      <iframe
        ref={frame}
        title={game.name}
        src={gamesApi.clientUrl(game)}
        sandbox="allow-scripts"
        allow="fullscreen"
        referrerPolicy="no-referrer"
        className="block w-full rounded-xl border border-slate-200 bg-white"
        style={{ height: height ?? 'max(24rem, calc(100vh - 13rem))' }}
      />
    </>
  );
}

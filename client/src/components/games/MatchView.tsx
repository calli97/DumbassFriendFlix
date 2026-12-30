import { useState } from 'react';
import { GameRoom } from '../../hooks/useGameRoom';
import { useShownStatus } from '../../hooks/useShownStatus';
import { Button } from '../ui/Button';
import { ColorDot } from './ColorDot';
import { GameFrame } from './GameFrame';
import { SaveGameModal } from './SaveGameModal';

/** The match: whose turn it is, the game and, at the end, the result. */
export function MatchView({ r }: { r: GameRoom }) {
  const { room, match, you, send } = r;
  const [shownSeq, setShownSeq] = useState<number | null>(null);
  const [saveOpen, setSaveOpen] = useState(false);
  const status = useShownStatus(match, shownSeq);
  if (!room?.game || !match || !you) return null;

  const isHost = room.hostId === you.userId;
  const active = status?.phase === 'playing' ? status.activePlayers : [];
  const online = new Set(room.members.filter((m) => m.online).map((m) => m.userId));
  const myTurn = match.me !== null && active.includes(match.me);

  function endMatch() {
    if (confirm('End this match for everyone? You can only continue what was saved with Save game.')) send({ t: 'host.reset' });
  }

  return (
    <div className="flex flex-col gap-3">
      {status?.phase === 'over' && (
        <section className="rounded-xl border border-indigo-200 bg-indigo-50 px-5 py-4 flex flex-wrap items-center gap-4">
          <div className="flex-1 min-w-[12rem]">
            <h2 className="font-semibold text-slate-900">Final result</h2>
            <ol className="mt-1 text-sm text-slate-700">
              {status.ranking.map((group, i) => (
                <li key={i} className={i === 0 ? 'font-semibold' : ''}>
                  {i + 1}. {group.map((id) => room.seats.find((s) => s.id === id)?.name ?? id).join(', ')}
                  {status.scores && ` (${group.map((id) => status.scores?.[id] ?? 0).join(', ')} points)`}
                </li>
              ))}
            </ol>
            {status.label && <p className="mt-1 text-sm text-slate-600">{status.label}</p>}
          </div>
          {isHost ? (
            <Button onClick={() => send({ t: 'host.reset' })}>Play again</Button>
          ) : (
            <span className="text-sm text-slate-600">{room.hostName} can start another one.</span>
          )}
        </section>
      )}

      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <ul className="flex flex-wrap gap-1.5 text-sm">
          {room.seats.map((s) => {
            const away = !s.left && !online.has(s.userId);
            return (
              <li
                key={s.id}
                className={[
                  'flex items-center gap-1.5 rounded-full border px-3 py-1',
                  active.includes(s.id) ? 'border-indigo-600 bg-indigo-600 text-white' : 'border-slate-300 bg-white text-slate-700',
                  s.left ? 'opacity-60' : '',
                ].join(' ')}
              >
                <ColorDot color={s.color} />
                {s.name}
                {s.id === match.me && ' (you)'}
                {s.left && ' (left)'}
                {away && ' (offline)'}
                {away && isHost && room.canRemove && (
                  <button
                    type="button"
                    className="underline"
                    onClick={() => {
                      if (confirm(`Remove ${s.name} from the match? The others go on, and it can't be undone.`)) {
                        send({ t: 'host.removePlayer', playerId: s.id });
                      }
                    }}
                  >
                    Remove
                  </button>
                )}
              </li>
            );
          })}
        </ul>
        <span className="text-sm text-slate-600">
          {match.me === null ? 'You are watching' : myTurn ? <b className="text-indigo-700">Your turn!</b> : ''}
          {status?.phase === 'playing' && status.label && `${match.me === null || myTurn ? ' · ' : ''}${status.label}`}
        </span>
        {room.phase === 'playing' && (
          <div className="ml-auto flex gap-2">
            {(isHost || match.me !== null) && (
              <Button variant="secondary" size="sm" onClick={() => setSaveOpen(true)}>
                Save game
              </Button>
            )}
            {isHost && (
              <Button variant="secondary" size="sm" onClick={endMatch}>
                End match
              </Button>
            )}
          </div>
        )}
      </div>

      <SaveGameModal open={saveOpen && room.phase === 'playing'} onClose={() => setSaveOpen(false)} r={r} />

      <GameFrame key={match.match} r={r} room={room} game={room.game} match={match} onShown={setShownSeq} />
    </div>
  );
}

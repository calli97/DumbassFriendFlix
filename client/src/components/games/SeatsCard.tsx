import { GameRoom } from '../../hooks/useGameRoom';
import { Button } from '../ui/Button';
import { Card, CardBody, CardHeader } from '../ui/Card';
import { ColorDot } from './ColorDot';
import { cssColor } from './colors';

/** Seats and colors, before the match starts. */
export function SeatsCard({ r }: { r: GameRoom }) {
  const { room, you, send } = r;
  const game = room?.game;
  if (!room || !you || !game) return null;

  const isHost = room.hostId === you.userId;
  const mine = room.seats.find((s) => s.userId === you.userId);
  const colors = game.colors ?? [];
  const taken = new Set(room.seats.filter((s) => s !== mine).map((s) => s.color));
  const saved = room.loaded !== undefined;
  const online = new Set(room.members.filter((m) => m.online).map((m) => m.userId));

  function sit(seat: number) {
    const color = mine?.color ?? colors.find((c) => !taken.has(c));
    send({ t: 'seat.take', seat, color });
  }

  return (
    <Card>
      <CardHeader className="flex items-center justify-between">
        <h2 className="font-semibold text-slate-900">Seats</h2>
        <span className="text-sm text-slate-500">
          {saved
            ? `${room.seats.filter((s) => s.userId).length} of ${room.seats.filter((s) => !s.left).length}`
            : `${room.seats.length} of ${game.players.min}–${game.players.max}`}
        </span>
      </CardHeader>
      <CardBody className="flex flex-col gap-4">
        {saved && (
          <p className="text-sm text-slate-500">
            Each seat is kept for whoever played it. If someone can&apos;t make it, {isHost ? 'you' : room.hostName} can free
            their seat for someone else.
          </p>
        )}
        <ol className="grid grid-cols-1 sm:grid-cols-2 gap-2">
          {(saved ? room.seats.map((s) => s.seat) : Array.from({ length: game.players.max }, (_, i) => i)).map((i) => {
            const seat = room.seats.find((s) => s.seat === i);
            const free = !seat || (saved && !seat.userId && !seat.left);
            return (
              <li
                key={i}
                className={[
                  'flex items-center gap-2 rounded-lg border px-3 min-h-[3rem] text-sm',
                  free ? 'border-dashed border-slate-300' : 'border-slate-300',
                  seat && seat === mine ? 'bg-indigo-50 border-indigo-300' : '',
                ].join(' ')}
              >
                <span className="text-slate-400 w-4">{i + 1}</span>
                {seat && free && (
                  <>
                    <ColorDot color={seat.color} />
                    <span className="flex-1 min-w-0 truncate text-slate-500">{seat.name}&apos;s seat</span>
                  </>
                )}
                {seat && !free ? (
                  <>
                    <ColorDot color={seat.color} />
                    <span className="flex-1 min-w-0 truncate font-medium text-slate-800">
                      {seat.name}
                      {seat === mine && <span className="font-normal text-slate-500"> (you)</span>}
                      {seat.left && <span className="font-normal text-slate-500"> (left)</span>}
                      {!seat.left && !online.has(seat.userId) && <span className="font-normal text-slate-500"> (offline)</span>}
                    </span>
                    {seat === mine && (
                      <Button variant="ghost" size="sm" onClick={() => send({ t: 'seat.leave' })}>
                        Leave
                      </Button>
                    )}
                    {isHost && seat !== mine && !seat.left && (
                      <Button
                        variant="ghost"
                        size="sm"
                        aria-label={`Free the seat of ${seat.name}`}
                        onClick={() => send({ t: 'host.freeSeat', seat: i })}
                      >
                        Free
                      </Button>
                    )}
                  </>
                ) : (
                  <Button variant="ghost" size="sm" className={seat ? '' : '-ml-2'} onClick={() => sit(i)}>
                    {mine ? 'Move here' : 'Sit here'}
                  </Button>
                )}
              </li>
            );
          })}
        </ol>

        {mine && !saved && colors.length > 0 && (
          <div className="flex flex-wrap items-center gap-2" role="radiogroup" aria-label="Your color">
            <span className="text-sm text-slate-600">Your color</span>
            {colors.map((c) => (
              <button
                key={c}
                type="button"
                role="radio"
                aria-checked={mine.color === c}
                aria-label={c}
                title={taken.has(c) ? `${c} (taken)` : c}
                disabled={taken.has(c)}
                onClick={() => send({ t: 'seat.take', seat: mine.seat, color: c })}
                className={[
                  'h-8 w-8 rounded-full border border-slate-400 disabled:opacity-20 disabled:cursor-not-allowed',
                  mine.color === c ? 'ring-2 ring-offset-2 ring-indigo-500' : '',
                ].join(' ')}
                style={{ background: cssColor(c) }}
              />
            ))}
          </div>
        )}
      </CardBody>
    </Card>
  );
}

import { GameRoom } from '../../hooks/useGameRoom';
import { Button } from '../ui/Button';
import { Card, CardBody, CardHeader } from '../ui/Card';

/** Who is in the room, and who hosts it. */
export function PeopleCard({ r }: { r: GameRoom }) {
  const { room, you, send } = r;
  if (!room || !you) return null;
  const isHost = room.hostId === you.userId;
  const hostOnline = room.members.some((m) => m.userId === room.hostId && m.online);

  return (
    <Card>
      <CardHeader>
        <h2 className="font-semibold text-slate-900">In the room</h2>
      </CardHeader>
      <CardBody className="flex flex-col gap-3">
        <ul className="flex flex-col gap-1.5 text-sm">
          {room.members.map((m) => (
            <li key={m.userId} className="flex items-center gap-2 min-h-[1.75rem]">
              <span
                className={`h-2 w-2 shrink-0 rounded-full ${m.online ? 'bg-emerald-500' : 'bg-slate-300'}`}
                role="img"
                aria-label={m.online ? 'Online' : 'Offline'}
              />
              <span className="min-w-0 truncate text-slate-800">
                {m.name}
                {m.userId === you.userId && <span className="text-slate-500"> (you)</span>}
              </span>
              {m.userId === room.hostId && (
                <span className="px-1.5 py-0.5 rounded text-xs bg-indigo-100 text-indigo-700">Host</span>
              )}
              {isHost && m.online && m.userId !== you.userId && (
                <Button
                  variant="ghost"
                  size="sm"
                  className="ml-auto whitespace-nowrap"
                  onClick={() => {
                    if (confirm(`Make ${m.name} the host of this room?`)) send({ t: 'host.transfer', userId: m.userId });
                  }}
                >
                  Make host
                </Button>
              )}
            </li>
          ))}
        </ul>
        {!hostOnline && (
          <div className="flex flex-col items-start gap-2 text-sm text-slate-600">
            <p>{room.hostName}, the host, is offline.</p>
            <Button variant="secondary" size="sm" onClick={() => send({ t: 'room.claimHost' })}>
              Become the host
            </Button>
          </div>
        )}
      </CardBody>
    </Card>
  );
}

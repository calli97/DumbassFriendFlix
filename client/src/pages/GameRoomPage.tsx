import { Link, useParams } from 'react-router-dom';
import { ChatCard } from '../components/games/ChatCard';
import { MatchView } from '../components/games/MatchView';
import { PeopleCard } from '../components/games/PeopleCard';
import { PhaseBadge } from '../components/games/PhaseBadge';
import { SeatsCard } from '../components/games/SeatsCard';
import { SetupCard } from '../components/games/SetupCard';
import { AdminLayout } from '../components/layout/AdminLayout';
import { UserLayout } from '../components/layout/UserLayout';
import { Spinner } from '../components/ui/Spinner';
import { useAuth } from '../context/AuthContext';
import { useGameRoom } from '../hooks/useGameRoom';

export function GameRoomPage() {
  const { id = '' } = useParams<{ id: string }>();
  const { user } = useAuth();
  const isAdmin = user?.roles.some((r) => r.name === 'ADMIN') ?? false;
  const r = useGameRoom(id);
  const { room } = r;

  const Layout = isAdmin ? AdminLayout : UserLayout;
  const inMatch = room?.phase === 'playing' || room?.phase === 'results';

  if (r.gone) {
    return (
      <Layout>
        <div className="text-center py-20 text-sm text-slate-600">
          <p>This room no longer exists.</p>
          <Link to="/games" className="mt-2 inline-block text-indigo-600 hover:underline">
            Back to the rooms
          </Link>
        </div>
      </Layout>
    );
  }

  return (
    <Layout wide={inMatch}>
      <div className="flex flex-wrap items-center gap-3 mb-4">
        <Link to="/games" className="text-sm text-indigo-600 hover:underline">
          ← Rooms
        </Link>
        {room && (
          <>
            <h1 className="text-xl font-semibold text-slate-900 break-words">{room.name}</h1>
            {/* During a match it would give the result away before the game shows it */}
            {!inMatch && <PhaseBadge phase={room.phase} />}
          </>
        )}
      </div>

      {room && r.status !== 'open' && (
        <p role="status" className="mb-4 px-4 py-2 rounded-md bg-amber-50 border border-amber-200 text-amber-800 text-sm">
          Connection lost. Reconnecting…
        </p>
      )}
      {r.notice && (
        <p
          role="alert"
          className="fixed top-4 left-1/2 -translate-x-1/2 z-50 max-w-[90vw] px-4 py-3 rounded-md bg-slate-900 text-white text-sm shadow-lg"
        >
          {r.notice}
        </p>
      )}

      {!room && (
        <div className="flex justify-center py-20">
          <Spinner />
        </div>
      )}

      {room && inMatch && (
        <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_20rem] items-start">
          <MatchView r={r} />
          <aside className="grid gap-4 md:grid-cols-2 xl:grid-cols-1">
            <ChatCard r={r} />
            <PeopleCard r={r} />
          </aside>
        </div>
      )}

      {room && !inMatch && (
        <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_20rem] items-start">
          <div className="flex flex-col gap-4 min-w-0">
            <SetupCard r={r} />
            {room.phase === 'configuring' && <SeatsCard r={r} />}
          </div>
          <div className="flex flex-col gap-4 min-w-0">
            <PeopleCard r={r} />
            <ChatCard r={r} />
          </div>
        </div>
      )}
    </Layout>
  );
}

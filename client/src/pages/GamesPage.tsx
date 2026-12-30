import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ApiError } from '../api/client';
import { gamesApi } from '../api/games.api';
import { CreateRoomModal } from '../components/games/CreateRoomModal';
import { PhaseBadge } from '../components/games/PhaseBadge';
import { SavedGamesList } from '../components/games/SavedGamesList';
import { AdminLayout } from '../components/layout/AdminLayout';
import { UserLayout } from '../components/layout/UserLayout';
import { Button } from '../components/ui/Button';
import { Spinner } from '../components/ui/Spinner';
import { useAuth } from '../context/AuthContext';
import { GameInfo, RoomSummary, SavedGame } from '../types/game.types';

const REFRESH_MS = 5000;

export function GamesPage() {
  const { user } = useAuth();
  const isAdmin = user?.roles.some((r) => r.name === 'ADMIN') ?? false;
  const navigate = useNavigate();

  const [games, setGames] = useState<GameInfo[]>([]);
  const [rooms, setRooms] = useState<RoomSummary[] | null>(null);
  const [error, setError] = useState('');
  const [modalOpen, setModalOpen] = useState(false);

  const loadRooms = useCallback(async () => {
    try {
      setRooms(await gamesApi.rooms());
      setError('');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load the rooms');
    }
  }, []);

  useEffect(() => {
    void loadRooms();
    const timer = setInterval(() => {
      if (document.visibilityState === 'visible') void loadRooms();
    }, REFRESH_MS);
    return () => clearInterval(timer);
  }, [loadRooms]);

  // Retried while empty: the games service may be starting
  useEffect(() => {
    if (rooms && games.length === 0) gamesApi.catalog().then(setGames, () => undefined);
  }, [rooms, games.length]);

  async function handleClose(room: RoomSummary) {
    if (!confirm(`Close "${room.name}"?${room.phase === 'playing' ? ' Its match will be lost, except what was saved.' : ''}`)) return;
    try {
      await gamesApi.closeRoom(room.id);
    } catch (err) {
      alert(err instanceof ApiError ? err.message : 'Failed to close the room');
    }
    void loadRooms();
  }

  async function handleContinue(save: SavedGame) {
    try {
      const { id } = await gamesApi.createRoom({ name: save.name, save: save.id });
      navigate(`/games/${id}`);
    } catch (err) {
      alert(err instanceof ApiError ? err.message : 'Failed to continue the game');
    }
  }

  const Layout = isAdmin ? AdminLayout : UserLayout;

  return (
    <Layout>
      <div className="flex items-center justify-between gap-4 mb-6">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Games</h1>
          <p className="text-sm text-slate-500 mt-0.5">Open a room and play with everyone else on Magiosflix.</p>
        </div>
        <Button onClick={() => setModalOpen(true)} disabled={games.length === 0} className="whitespace-nowrap">
          + New Room
        </Button>
      </div>

      {error && (
        <div role="alert" className="mb-4 px-4 py-3 rounded-md bg-red-50 border border-red-200 text-red-600 text-sm">
          {error}
        </div>
      )}

      {!rooms && !error && (
        <div className="flex justify-center py-20">
          <Spinner />
        </div>
      )}

      {rooms?.length === 0 && (
        <p className="text-center py-20 text-slate-500 text-sm">No open rooms. Create one and the others will see it here.</p>
      )}

      {rooms && rooms.length > 0 && (
        <ul className="flex flex-col gap-3">
          {rooms.map((room) => (
            <li
              key={room.id}
              className="bg-white rounded-xl border border-slate-200 px-5 py-4 flex flex-wrap items-center gap-x-4 gap-y-3"
            >
              <div className="flex-1 min-w-[14rem]">
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="font-semibold text-slate-900 break-words">{room.name}</h2>
                  <PhaseBadge phase={room.phase} />
                  {room.yourTurn && (
                    <span className="px-2 py-0.5 rounded text-xs font-medium bg-indigo-600 text-white">Your turn</span>
                  )}
                </div>
                <p className="text-sm text-slate-600 mt-1">
                  {room.gameName} · {room.players.length}/{room.maxPlayers} players
                  {room.players.length > 0 && `: ${room.players.join(', ')}`}
                </p>
                <p className="text-xs text-slate-500 mt-0.5">
                  Hosted by {room.hostName} · {room.online} online
                </p>
              </div>
              <div className="flex gap-2">
                {(isAdmin || room.hostId === String(user?.id)) && (
                  <Button variant="secondary" size="sm" onClick={() => handleClose(room)}>
                    Close
                  </Button>
                )}
                <Button size="sm" onClick={() => navigate(`/games/${room.id}`)}>
                  {room.phase === 'playing' && !room.seated ? 'Watch' : 'Enter'}
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}

      <section className="mt-10">
        <h2 className="text-lg font-semibold text-slate-900">Saved games</h2>
        <p className="text-sm text-slate-500 mt-0.5 mb-4">
          Matches someone saved with the Save game button. Whoever played one can continue it in a new room.
        </p>
        <SavedGamesList action="Continue" onPick={handleContinue} />
      </section>

      <CreateRoomModal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        games={games}
        onCreated={(id) => navigate(`/games/${id}`)}
      />
    </Layout>
  );
}

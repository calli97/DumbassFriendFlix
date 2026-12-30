import { FormEvent, useEffect, useState } from 'react';
import { ApiError } from '../../api/client';
import { gamesApi } from '../../api/games.api';
import { useAuth } from '../../context/AuthContext';
import { GameInfo } from '../../types/game.types';
import { Button } from '../ui/Button';
import { Input } from '../ui/Input';
import { Modal } from '../ui/Modal';

interface CreateRoomModalProps {
  open: boolean;
  onClose: () => void;
  games: GameInfo[];
  onCreated: (roomId: string) => void;
}

export function CreateRoomModal({ open, onClose, games, onCreated }: CreateRoomModalProps) {
  const { user } = useAuth();
  const [name, setName] = useState('');
  const [game, setGame] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setName(`${user?.username ?? ''}'s room`.slice(0, 60));
    setGame(games[0]?.id ?? '');
    setError('');
  }, [open]);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError('');
    try {
      const { id } = await gamesApi.createRoom({ name: name.trim(), game });
      onCreated(id);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to create the room');
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal open={open} onClose={onClose} title="New room" maxWidth="max-w-lg">
      <form onSubmit={handleSubmit} className="flex flex-col gap-4">
        <Input label="Name" value={name} maxLength={60} required onChange={(e) => setName(e.target.value)} />

        <fieldset className="flex flex-col gap-2">
          <legend className="text-sm font-medium text-slate-700 mb-1">Game</legend>
          {games.map((g) => (
            <label
              key={g.id}
              className={[
                'flex gap-3 rounded-lg border p-3 cursor-pointer transition-colors',
                game === g.id ? 'border-indigo-500 bg-indigo-50' : 'border-slate-200 hover:bg-slate-50',
              ].join(' ')}
            >
              <input
                type="radio"
                name="game"
                value={g.id}
                checked={game === g.id}
                onChange={() => setGame(g.id)}
                className="mt-1 accent-indigo-600"
              />
              <span>
                <span className="block text-sm font-medium text-slate-900">
                  {g.name}{' '}
                  <span className="font-normal text-slate-500">
                    · {g.players.min}–{g.players.max} players
                  </span>
                </span>
                {g.description && <span className="block text-xs text-slate-500 mt-0.5">{g.description}</span>}
              </span>
            </label>
          ))}
        </fieldset>

        {error && (
          <p role="alert" className="text-sm text-red-600">
            {error}
          </p>
        )}

        <div className="flex justify-end gap-2">
          <Button type="button" variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" loading={saving} disabled={!name.trim() || !game}>
            Create room
          </Button>
        </div>
      </form>
    </Modal>
  );
}

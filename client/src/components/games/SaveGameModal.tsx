import { FormEvent, useEffect, useState } from 'react';
import { ApiError } from '../../api/client';
import { gamesApi } from '../../api/games.api';
import { GameRoom } from '../../hooks/useGameRoom';
import { SavedGame } from '../../types/game.types';
import { Button } from '../ui/Button';
import { Input } from '../ui/Input';
import { Modal } from '../ui/Modal';

interface SaveGameModalProps {
  open: boolean;
  onClose: () => void;
  r: GameRoom;
}

const NEW = 0;

/** Saves the match as a new saved game or over one of the same game. */
export function SaveGameModal({ open, onClose, r }: SaveGameModalProps) {
  const { room, send } = r;
  const [saves, setSaves] = useState<SavedGame[] | null>(null);
  const [target, setTarget] = useState(NEW);
  const [name, setName] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open || !room) return;
    let current = true;
    setSaves(null);
    setTarget(NEW);
    setName(room.name);
    setError('');
    gamesApi.saves().then(
      (all) => {
        if (!current) return;
        const usable = all.filter((s) => s.mine && s.gameId === room.game?.id);
        setSaves(usable);
        // The one this match comes from is the likely choice
        if (usable.some((s) => s.id === room.saveId)) setTarget(room.saveId!);
      },
      (err) => {
        if (current) setError(err instanceof ApiError ? err.message : 'Failed to load the saved games');
      },
    );
    return () => {
      current = false;
    };
  }, [open]);

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const old = saves?.find((s) => s.id === target);
    const sent = send(
      old ? { t: 'match.save', name: old.name, saveId: old.id } : { t: 'match.save', name: name.trim() },
    );
    if (sent) onClose();
    else setError('There is no connection right now. Try again in a moment.');
  }

  const option = (id: number, title: string, detail?: string) => (
    <label
      key={id}
      className={[
        'flex gap-3 rounded-lg border p-3 cursor-pointer transition-colors',
        target === id ? 'border-indigo-500 bg-indigo-50' : 'border-slate-200 hover:bg-slate-50',
      ].join(' ')}
    >
      <input
        type="radio"
        name="save"
        checked={target === id}
        onChange={() => setTarget(id)}
        className="mt-1 accent-indigo-600"
      />
      <span className="min-w-0">
        <span className="block text-sm font-medium text-slate-900 break-words">{title}</span>
        {detail && <span className="block text-xs text-slate-500 mt-0.5">{detail}</span>}
      </span>
    </label>
  );

  return (
    <Modal open={open} onClose={onClose} title="Save game" maxWidth="max-w-lg">
      <form onSubmit={handleSubmit} className="flex flex-col gap-4">
        <fieldset className="flex flex-col gap-2">
          <legend className="sr-only">Where to save</legend>
          {option(NEW, 'New saved game')}
          {saves?.map((s) =>
            option(
              s.id,
              `Overwrite "${s.name}"`,
              `${s.players.join(', ')} · ${new Date(s.updatedAt).toLocaleString()} · ${s.moves} ${s.moves === 1 ? 'move' : 'moves'}`,
            ),
          )}
        </fieldset>

        {target === NEW && (
          <Input label="Name" value={name} maxLength={60} required onChange={(e) => setName(e.target.value)} />
        )}

        {error && (
          <p role="alert" className="text-sm text-red-600">
            {error}
          </p>
        )}

        <div className="flex justify-end gap-2">
          <Button type="button" variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={(!saves && !error) || (target === NEW && !name.trim())}>
            {target === NEW ? 'Save' : 'Overwrite'}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

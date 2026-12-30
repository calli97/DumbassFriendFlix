import { useCallback, useEffect, useState } from 'react';
import { ApiError } from '../../api/client';
import { gamesApi } from '../../api/games.api';
import { SavedGame } from '../../types/game.types';
import { Button } from '../ui/Button';

interface SavedGamesListProps {
  /** Label of the button of each game */
  action: string;
  onPick: (save: SavedGame) => void;
}

/** Every saved game. Only those who played one can use it. */
export function SavedGamesList({ action, onPick }: SavedGamesListProps) {
  const [saves, setSaves] = useState<SavedGame[] | null>(null);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    try {
      setSaves(await gamesApi.saves());
      setError('');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load the saved games');
    }
  }, []);

  useEffect(() => void load(), [load]);

  async function handleDelete(save: SavedGame) {
    if (!confirm(`Delete the saved game "${save.name}"? It can't be undone.`)) return;
    try {
      await gamesApi.deleteSave(save.id);
    } catch (err) {
      alert(err instanceof ApiError ? err.message : 'Failed to delete the saved game');
    }
    void load();
  }

  if (error) {
    return (
      <p role="alert" className="text-sm text-red-600">
        {error}
      </p>
    );
  }
  if (!saves) return <p className="text-sm text-slate-500">Loading…</p>;
  if (saves.length === 0) return <p className="text-sm text-slate-500">No saved games yet.</p>;

  return (
    <ul className="flex flex-col gap-3">
      {saves.map((save) => (
        <li
          key={save.id}
          className="bg-white rounded-xl border border-slate-200 px-5 py-4 flex flex-wrap items-center gap-x-4 gap-y-3"
        >
          <div className="flex-1 min-w-[14rem]">
            <h3 className="font-semibold text-slate-900 break-words">{save.name}</h3>
            <p className="text-sm text-slate-600 mt-1">
              {save.gameName}: {save.players.join(', ')}
            </p>
            <p className="text-xs text-slate-500 mt-0.5">
              Saved by {save.savedBy} · {new Date(save.updatedAt).toLocaleString()} · {save.moves}{' '}
              {save.moves === 1 ? 'move' : 'moves'}
            </p>
            {!save.available && (
              <p className="text-xs text-amber-700 mt-0.5">Its game was removed or changed its rules, so it can&apos;t go on.</p>
            )}
          </div>
          {save.mine && (
            <div className="flex gap-2">
              <Button variant="secondary" size="sm" onClick={() => handleDelete(save)}>
                Delete
              </Button>
              {save.available && (
                <Button size="sm" onClick={() => onPick(save)}>
                  {action}
                </Button>
              )}
            </div>
          )}
        </li>
      ))}
    </ul>
  );
}

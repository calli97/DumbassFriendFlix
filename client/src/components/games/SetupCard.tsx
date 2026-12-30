import { useEffect, useState } from 'react';
import { gamesApi } from '../../api/games.api';
import { GameRoom } from '../../hooks/useGameRoom';
import { GameInfo, GameOption, OptionValues } from '../../types/game.types';
import { Button } from '../ui/Button';
import { Card, CardBody, CardHeader } from '../ui/Card';
import { Input } from '../ui/Input';
import { Modal } from '../ui/Modal';
import { Select } from '../ui/Select';
import { SavedGamesList } from './SavedGamesList';

/** Game, options and start button. Only the host can change them. */
export function SetupCard({ r }: { r: GameRoom }) {
  const { room, you, send } = r;
  const [games, setGames] = useState<GameInfo[]>([]);
  const [savesOpen, setSavesOpen] = useState(false);
  const isHost = !!room && room.hostId === you?.userId;

  useEffect(() => {
    if (!isHost) return;
    // Without the list the host can still play the current game
    gamesApi.catalog().then(setGames, () => undefined);
  }, [isHost]);

  if (!room) return null;
  const { game } = room;
  const seated = room.seats.length;
  const vacant = room.loaded ? room.seats.filter((s) => !s.userId && !s.left) : [];
  const enough = !!game && (room.loaded ? vacant.length === 0 : seated >= game.players.min);

  return (
    <Card>
      <CardHeader>
        <h2 className="font-semibold text-slate-900">{game?.name ?? 'Game'}</h2>
        {game?.description && <p className="text-sm text-slate-500 mt-1">{game.description}</p>}
      </CardHeader>
      <CardBody className="flex flex-col gap-4">
        {room.phase === 'unavailable' && (
          <p className="text-sm text-slate-600">
            The game of this room was removed or updated with new rules, so its match can&apos;t go on.{' '}
            {isHost ? 'Pick a game to start a new one.' : `${room.hostName} has to pick a new game.`}
          </p>
        )}

        {room.loaded && (
          <div className="flex flex-wrap items-center gap-3 rounded-md bg-indigo-50 border border-indigo-200 px-4 py-3">
            <p className="flex-1 min-w-[12rem] text-sm text-slate-700">
              Continuing the saved game <b className="break-words">{room.loaded}</b>
            </p>
            {isHost && game && (
              <Button variant="secondary" size="sm" onClick={() => send({ t: 'host.chooseGame', game: game.id })}>
                Start a new one instead
              </Button>
            )}
          </div>
        )}

        {isHost && games.length > 0 && (
          <Select
            label="Game"
            value={game?.id ?? ''}
            placeholder="Pick a game"
            options={games.map((g) => ({ value: g.id, label: `${g.name} (${g.players.min}–${g.players.max} players)` }))}
            onChange={(id) => send({ t: 'host.chooseGame', game: id })}
          />
        )}

        {isHost && !room.loaded && (
          <Button variant="secondary" className="self-start" onClick={() => setSavesOpen(true)}>
            Continue a saved game
          </Button>
        )}

        {game?.optionDefs?.map((option) => (
          <OptionField
            key={`${game.id}/${option.id}`}
            option={option}
            value={room.options?.[option.id] ?? option.default}
            disabled={!isHost || room.loaded !== undefined}
            onChange={(value) => send({ t: 'host.setOptions', options: { [option.id]: value } })}
          />
        ))}

        {game && isHost && (
          <Button onClick={() => send({ t: 'host.start' })} disabled={!enough || r.status !== 'open'} size="lg">
            {room.loaded ? 'Continue match' : 'Start match'}
          </Button>
        )}
        {vacant.length > 0 && (
          <p className="text-sm text-slate-500">
            Someone has to take the {vacant.length === 1 ? 'seat' : 'seats'} of {vacant.map((s) => s.name).join(', ')}.
          </p>
        )}
        {game && !enough && !room.loaded && (
          <p className="text-sm text-slate-500">
            {game.players.min - seated} more {game.players.min - seated === 1 ? 'player has' : 'players have'} to sit down.
          </p>
        )}
        {game && enough && !isHost && (
          <p className="text-sm text-slate-500">Waiting for {room.hostName} to start the match.</p>
        )}
      </CardBody>

      <Modal open={savesOpen} onClose={() => setSavesOpen(false)} title="Continue a saved game" maxWidth="max-w-2xl">
        <SavedGamesList
          action="Load"
          onPick={(save) => {
            send({ t: 'host.loadSave', saveId: save.id });
            setSavesOpen(false);
          }}
        />
      </Modal>
    </Card>
  );
}

interface OptionFieldProps {
  option: GameOption;
  value: OptionValues[string];
  disabled: boolean;
  onChange: (value: OptionValues[string]) => void;
}

function OptionField({ option, value, disabled, onChange }: OptionFieldProps) {
  switch (option.type) {
    case 'bool':
      return (
        <label className="flex items-center gap-2 text-sm text-slate-700">
          <input
            type="checkbox"
            checked={Boolean(value)}
            disabled={disabled}
            onChange={(e) => onChange(e.target.checked)}
            className="h-4 w-4 accent-indigo-600"
          />
          {option.label}
        </label>
      );
    case 'choice':
      return (
        <Select label={option.label} value={String(value)} disabled={disabled} options={option.choices} onChange={onChange} />
      );
    case 'int':
      return <NumberField option={option} value={Number(value)} disabled={disabled} onChange={onChange} />;
  }
}

function NumberField({ option, value, disabled, onChange }: OptionFieldProps & { option: { type: 'int' }; value: number }) {
  const { label, min, max } = option as Extract<GameOption, { type: 'int' }>;
  const [text, setText] = useState(String(value));
  useEffect(() => setText(String(value)), [value]);

  function commit() {
    const n = Number(text);
    const valid = text.trim() !== '' && Number.isInteger(n) && n >= (min ?? -Infinity) && n <= (max ?? Infinity);
    if (!valid) setText(String(value));
    else if (n !== value) onChange(n);
  }

  return (
    <Input
      label={label}
      type="number"
      min={min}
      max={max}
      value={text}
      disabled={disabled}
      onChange={(e) => setText(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => e.key === 'Enter' && commit()}
    />
  );
}

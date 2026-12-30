import { RoomPhase } from '../../types/game.types';

const PHASES: Record<RoomPhase, { label: string; className: string }> = {
  configuring: { label: 'Waiting for players', className: 'bg-amber-100 text-amber-700' },
  playing: { label: 'Playing', className: 'bg-emerald-100 text-emerald-700' },
  results: { label: 'Finished', className: 'bg-slate-100 text-slate-600' },
  unavailable: { label: 'Needs a new game', className: 'bg-red-50 text-red-600' },
};

export function PhaseBadge({ phase }: { phase: RoomPhase }) {
  const { label, className } = PHASES[phase];
  return (
    <span className={`inline-flex items-center whitespace-nowrap px-2 py-0.5 rounded text-xs font-medium ${className}`}>
      {label}
    </span>
  );
}

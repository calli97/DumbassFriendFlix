import { useEffect, useRef, useState } from 'react';
import { GameStatus, MatchState } from '../types/game.types';

/** If the game doesn't say it caught up in this time, show the new status anyway. */
const MAX_WAIT_MS = 20_000;

/**
 * Status that goes with what the game is showing: while it animates a move it is
 * still the previous one, so as not to give away the turn or the result.
 * `shownSeq` is the last state the game says it shows (null = it doesn't say).
 */
export function useShownStatus(match: MatchState | null, shownSeq: number | null): GameStatus | undefined {
  const [late, setLate] = useState<string | null>(null);
  const last = useRef<GameStatus | undefined>(undefined);
  const key = match && `${match.match}/${match.seq}`;
  const caughtUp = !match || shownSeq === null || shownSeq >= match.seq || late === key;

  useEffect(() => {
    if (caughtUp) return;
    const timer = setTimeout(() => setLate(key), MAX_WAIT_MS);
    return () => clearTimeout(timer);
  }, [caughtUp, key]);

  useEffect(() => {
    if (caughtUp) last.current = match?.status;
  }, [caughtUp, match]);

  return caughtUp ? match?.status : last.current;
}

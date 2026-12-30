/** Mirrors games/server/internal/room/protocol.go */

export type Json = null | boolean | number | string | Json[] | { [key: string]: Json };

export type GameOption =
  | { id: string; label: string; type: 'bool'; default: boolean }
  | { id: string; label: string; type: 'int'; default: number; min?: number; max?: number }
  | { id: string; label: string; type: 'choice'; default: string; choices: { value: string; label: string }[] };

export type OptionValues = Record<string, boolean | number | string>;

export interface GameInfo {
  id: string;
  name: string;
  version: string;
  description?: string;
  players: { min: number; max: number };
  colors?: string[];
  optionDefs?: GameOption[];
  /** Page of the game for the iframe, relative to /games */
  clientPath: string;
}

export type RoomPhase = 'configuring' | 'playing' | 'results' | 'unavailable';

export interface RoomSummary {
  id: string;
  name: string;
  phase: RoomPhase;
  hostId: string;
  hostName: string;
  gameName: string;
  players: string[];
  maxPlayers: number;
  online: number;
  seated: boolean;
  yourTurn: boolean;
  updatedAt: string;
}

export interface Member {
  userId: string;
  name: string;
  online: boolean;
}

export interface Player {
  id: string;
  name: string;
  seat: number;
  color?: string;
  team?: number;
  /** Removed from the match by the host */
  left?: boolean;
}

export type Seat = Player & { userId: string };

export interface RoomState {
  id: string;
  name: string;
  phase: RoomPhase;
  hostId: string;
  hostName: string;
  members: Member[];
  game?: GameInfo;
  seats: Seat[];
  options: OptionValues | null;
  /** The game lets the host remove a player who disconnected */
  canRemove: boolean;
}

export type GameStatus =
  | { phase: 'playing'; activePlayers: string[]; adminMoves?: boolean; label?: string }
  | { phase: 'over'; ranking: string[][]; scores?: Record<string, number>; label?: string };

export interface MoveError {
  code: string;
  message: string;
}

export interface MatchState {
  /** Tells one match of the room from the next */
  match: number;
  /** Player id, or null when watching */
  me: string | null;
  view: Json;
  status: GameStatus;
  seq: number;
}

export type ClientMessage =
  | { t: 'chat.send'; text: string }
  | { t: 'seat.take'; seat: number; color?: string }
  | { t: 'seat.leave' }
  | { t: 'room.claimHost' }
  // Only the host:
  | { t: 'host.freeSeat'; seat: number }
  | { t: 'host.transfer'; userId: string }
  | { t: 'host.chooseGame'; game: string }
  | { t: 'host.setOptions'; options: OptionValues }
  | { t: 'host.start' }
  | { t: 'host.reset' }
  | { t: 'host.removePlayer'; playerId: string }
  | { t: 'match.move'; moveId: string; move: Json };

export type ServerMessage =
  | { t: 'welcome'; you: Member }
  | { t: 'room'; room: RoomState }
  | { t: 'chat'; from: string; text: string; at: string }
  | ({ t: 'match.state' } & MatchState)
  | { t: 'match.moveResult'; moveId: string; ok: boolean; error?: MoveError }
  | { t: 'error'; code: string; message: string }
  | { t: 'closed' };

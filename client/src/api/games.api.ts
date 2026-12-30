import { apiClient, API_BASE } from './client';
import { GameInfo, RoomSummary, SavedGame } from '../types/game.types';

export const gamesApi = {
  catalog: (): Promise<GameInfo[]> => apiClient.get('/games/catalog'),

  rooms: (): Promise<RoomSummary[]> => apiClient.get('/games/rooms'),

  createRoom: (payload: { name: string; game: string } | { name: string; save: number }): Promise<{ id: string }> =>
    apiClient.post('/games/rooms', payload),

  closeRoom: (id: string): Promise<void> => apiClient.delete(`/games/rooms/${id}`),

  saves: (): Promise<SavedGame[]> => apiClient.get('/games/saves'),

  deleteSave: (id: number): Promise<void> => apiClient.delete(`/games/saves/${id}`),

  /** Page of a game, for the iframe */
  clientUrl: (game: GameInfo): string => `${API_BASE}/games/${game.clientPath}`,

  /** The token goes as a subprotocol: browsers can't set headers here */
  openSocket: (roomId: string): WebSocket => {
    const url = new URL(`${API_BASE}/games/rooms/${roomId}/ws`, window.location.href);
    url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
    return new WebSocket(url, ['magiosflix.games', localStorage.getItem('access_token') ?? '']);
  },
};

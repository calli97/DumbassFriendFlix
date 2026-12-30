const COLORS: Record<string, string> = {
  rojo: '#d33',
  azul: '#2a6fdb',
  verde: '#2a9d55',
  amarillo: '#e8b500',
  negro: '#222',
  blanco: '#fff',
  naranja: '#f07b1d',
  violeta: '#8a4fd8',
  rosa: '#e75fa6',
  celeste: '#36b4e5',
  gris: '#888',
  marron: '#8b5a2b',
};

/** CSS color for a color named by a game */
export function cssColor(name: string): string {
  return /^#[0-9a-fA-F]{3,8}$/.test(name) ? name : (COLORS[name.toLowerCase()] ?? '#999');
}

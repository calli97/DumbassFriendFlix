import { cssColor } from './colors';

export function ColorDot({ color }: { color?: string }) {
  if (!color) return null;
  return (
    <span
      className="inline-block h-3 w-3 shrink-0 rounded-full border border-slate-400"
      style={{ background: cssColor(color) }}
      title={color}
    />
  );
}

import { FormEvent, useEffect, useRef, useState } from 'react';
import { GameRoom } from '../../hooks/useGameRoom';
import { Button } from '../ui/Button';
import { Card, CardHeader } from '../ui/Card';

export function ChatCard({ r }: { r: GameRoom }) {
  const [text, setText] = useState('');
  const list = useRef<HTMLOListElement>(null);

  useEffect(() => {
    if (list.current) list.current.scrollTop = list.current.scrollHeight;
  }, [r.chat]);

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (text.trim() && r.send({ t: 'chat.send', text })) setText('');
  }

  return (
    <Card className="flex flex-col">
      <CardHeader>
        <h2 className="font-semibold text-slate-900">Chat</h2>
      </CardHeader>
      <ol ref={list} aria-live="polite" className="h-56 overflow-y-auto px-6 py-3 flex flex-col gap-1 text-sm">
        {r.chat.length === 0 && <li className="text-slate-500">No messages yet.</li>}
        {r.chat.map((line, i) => (
          <li key={`${line.at}/${i}`} className="break-words text-slate-700">
            <b className="font-medium text-slate-900">{line.from}:</b> {line.text}
          </li>
        ))}
      </ol>
      <form onSubmit={handleSubmit} className="flex gap-2 border-t border-slate-100 p-3">
        <input
          value={text}
          maxLength={500}
          onChange={(e) => setText(e.target.value)}
          placeholder="Write something…"
          aria-label="Message"
          className="flex-1 min-w-0 rounded-md border border-slate-300 px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-300"
        />
        <Button type="submit" disabled={!text.trim() || r.status !== 'open'}>
          Send
        </Button>
      </form>
    </Card>
  );
}

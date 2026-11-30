import { AudioLines, Mic, Send, X } from 'lucide-react';
import { useState } from 'react';
import { MicStatus } from '../controllers/useBoloBhai';

interface Props {
  micStatus: MicStatus;
  liveTranscript: string;
  onToggleMic: () => void;
  onSendText: (text: string) => void;
}

const LABELS: Record<MicStatus, string> = {
  idle: 'Tap mic or type',
  listening: 'Listening...',
  processing: 'Thinking...',
  speaking: 'Speaking...',
};

export function MicBar({ micStatus, liveTranscript, onToggleMic, onSendText }: Props) {
  const [text, setText] = useState('');
  const isActive = micStatus !== 'idle';

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!text.trim()) return;
    onSendText(text.trim());
    setText('');
  };

  return (
    <div className="fixed bottom-0 inset-x-0 px-4 pb-5 pt-2 pointer-events-none">
      <div className="max-w-md mx-auto flex flex-col items-center gap-3 pointer-events-auto">
        {isActive && (
          <div className="flex flex-col items-center gap-2">
            <div
              aria-label={LABELS[micStatus]}
              className={`h-20 w-20 rounded-full shadow-xl border border-white/60 bg-gradient-to-b from-indigo-500 via-blue-400 to-white ${
                micStatus === 'listening' ? 'animate-pulse scale-105' : 'animate-spin'
              } transition-transform`}
            />
            {liveTranscript && (
              <div className="rounded-full bg-white/95 border border-slate-200 px-4 py-1 text-sm text-slate-700 shadow-sm">
                "{liveTranscript}"
              </div>
            )}
          </div>
        )}

        <form
          onSubmit={handleSubmit}
          className="w-full flex items-center gap-2 rounded-full bg-white/95 backdrop-blur border border-slate-200 shadow-lg pl-4 pr-1.5 py-1.5"
        >
          <input
            type="text"
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder="Ask BoloBhai..."
            className="flex-1 bg-transparent text-base text-slate-900 placeholder:text-slate-400 focus:outline-none min-h-[44px]"
          />

          {text.trim() ? (
            <button
              type="submit"
              aria-label="Send"
              className="h-11 w-11 shrink-0 rounded-full bg-blue-600 text-white flex items-center justify-center shadow-sm active:scale-95 transition"
            >
              <Send className="w-5 h-5" />
            </button>
          ) : (
            <button
              type="button"
              onClick={onToggleMic}
              aria-label={LABELS[micStatus]}
              className={`h-11 w-11 shrink-0 rounded-full flex items-center justify-center text-white shadow-sm active:scale-95 transition ${
                isActive ? 'bg-slate-900' : 'bg-blue-600'
              }`}
            >
              {isActive ? (
                <X className="w-5 h-5" />
              ) : (
                <AudioLines className="w-5 h-5" />
              )}
            </button>
          )}
        </form>

        <span className="sr-only">{LABELS[micStatus]}</span>
        <Mic className="hidden" />
      </div>
    </div>
  );
}

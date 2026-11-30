import { AlertTriangle, Receipt, Sparkles, VolumeX } from 'lucide-react';
import { useEffect, useRef } from 'react';
import { useBoloBhai } from './controllers/useBoloBhai';
import { MicBar } from './views/MicBar';
import { ViewRegistry } from './views/ViewRegistry';

export function App() {
  const { messages, liveTranscript, micStatus, demoMode, loading, sendEvent, toggleMic, stopSpeaking } = useBoloBhai();
  const bottomRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages, loading]);

  return (
    <div className="min-h-screen bg-[#f8fafc] text-[#0f172a] pb-36">
      <header className="sticky top-0 z-10 bg-white border-b border-[#e2e8f0] px-4 h-14 flex items-center">
        <div className="max-w-2xl w-full mx-auto flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <div className="h-8 w-8 rounded-lg bg-[#2563eb] text-white flex items-center justify-center">
              <Receipt className="w-4 h-4" />
            </div>
            <div>
              <h1 className="text-sm font-semibold text-[#0f172a] leading-tight">{`BoloBhai Voice Billing (Prototype)`}</h1>
            </div>
          </div>
          {demoMode && (
            <span className="rounded-full bg-[#fef3c7] text-[#b45309] px-2.5 py-1 text-xs font-medium">
              Demo Mode
            </span>
          )}        </div>
      </header>

      <main className="max-w-2xl mx-auto px-4 pt-4 space-y-3">
        {demoMode && (
          <div className="flex items-start gap-2.5 rounded-xl bg-[#fef3c7] border border-[#fde68a] px-4 py-3 text-sm text-[#92400e]">
            <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5 text-[#b45309]" />
            <div>
              <p className="font-semibold">API Keys Not Set</p>
              <p className="text-xs mt-0.5">
                Voice recognition, AI responses, and PDF generation require <code>GROQ_API_KEY</code> and <code>SARVAM_API_KEY</code> to be set. The app is running in demo/offline mode — set the keys in your <code>.env</code> file to enable full functionality.
              </p>
            </div>
          </div>
        )}
        {messages.map((msg, idx) =>
          msg.role === 'user' ? (
            <div key={msg.id} className="flex justify-end">
              <div className="rounded-2xl rounded-br-sm bg-[#2563eb] text-white px-4 py-2 text-sm shadow-xs max-w-[85%]">
                {msg.text}
              </div>
            </div>
          ) : (
            <div key={msg.id} className="space-y-2.5">
              <div className="flex items-start gap-2.5 rounded-xl bg-white border border-[#e2e8f0] px-4 py-3 text-sm text-[#0f172a] shadow-xs max-w-[95%]">
                <Sparkles className="w-4 h-4 text-[#2563eb] shrink-0 mt-0.5" />
                <p className="leading-relaxed">{msg.text}</p>
                <button onClick={stopSpeaking} className="ml-2 text-gray-500 hover:text-gray-700" aria-label="Mute">
                  <VolumeX className="w-4 h-4" />
                </button>
              </div>
              {msg.view && idx === messages.length - 1 && (
                <ViewRegistry view={msg.view} loading={loading} sendEvent={sendEvent} onRetryMic={toggleMic} />
              )}
            </div>
          )
        )}
        {loading && (
          <div className="rounded-xl bg-white border border-[#e2e8f0] px-4 py-3 text-sm text-[#64748b] w-32 animate-pulse">
            Thinking...
          </div>
        )}
        <div ref={bottomRef} />
      </main>

      <MicBar
        micStatus={micStatus}
        liveTranscript={liveTranscript}
        onToggleMic={toggleMic}
        onSendText={(text) => sendEvent({ type: 'text', text })}
      />
    </div>
  );
}

export default App;

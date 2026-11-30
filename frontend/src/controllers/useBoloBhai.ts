import { useCallback, useEffect, useRef, useState } from 'react';
import { TurnResponse, ViewPayload } from '../models/viewSchemas';

export type MicStatus = 'idle' | 'listening' | 'processing' | 'speaking';

export interface ChatItem {
  id: string;
  role: 'user' | 'assistant';
  text: string;
  view?: ViewPayload;
}

export function useBoloBhai() {
  const [sessionId, setSessionId] = useState<string | null>(null);
  const [messages, setMessages] = useState<ChatItem[]>([]);
  const [liveTranscript, setLiveTranscript] = useState<string>('');
  const [micStatus, setMicStatus] = useState<MicStatus>('idle');
  const [demoMode, setDemoMode] = useState<boolean>(false);
  const [loading, setLoading] = useState<boolean>(false);

  const latestTurnRef = useRef<string>('');
  const mediaRecorderRef = useRef<MediaRecorder | null>(null);
  const chunksRef = useRef<Blob[]>([]);
  const audioRef = useRef<HTMLAudioElement | null>(null);

  useEffect(() => {
    if (navigator.mediaDevices?.getUserMedia) {
      navigator.mediaDevices
        .getUserMedia({ audio: true })
        .then((stream) => stream.getTracks().forEach((t) => t.stop()))
        .catch(() => {
          setMessages((prev) => [
            ...prev,
            {
              id: `mic-perm-${Date.now()}`,
              role: 'assistant',
              text: 'Microphone permission denied. Please allow mic access in your browser.',
              view: {
                v: 1,
                type: 'error_banner',
                data: { kind: 'permission_denied', message: 'Microphone permission denied. Please allow mic access.' },
              },
            },
          ]);
        });
    }

    fetch('/api/v1/voice/sessions', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' })
      .then((r) => r.json())
      .then((data) => {
        setSessionId(data.session_id);
        setMessages([
          {
            id: 'init',
            role: 'assistant',
            text: 'To get started, add a customer, then add a product, and finally create an invoice. The invoice will be generated as a PDF. We support many features, This is Prototype so many things are broken',
          },
        ]);
      })
      .catch(() => {
        setMessages([
          {
            id: 'err-init',
            role: 'assistant',
            text: 'Cannot connect to backend.',
            view: {
              v: 1,
              type: 'error_banner',
              data: { kind: 'offline', message: 'Cannot connect to backend.' },
            },
          },
        ]);
      });
  }, []);

  const stopSpeaking = useCallback(() => {
    if (audioRef.current) {
      audioRef.current.pause();
      audioRef.current = null;
    }
    if ('speechSynthesis' in window) {
      window.speechSynthesis.cancel();
    }
  }, []);

  const speakText = useCallback(async (text: string) => {
    if (!text) return;
    if (audioRef.current) {
      audioRef.current.pause();
      audioRef.current = null;
    }
    if ('speechSynthesis' in window) {
      window.speechSynthesis.cancel();
    }

    try {
      const res = await fetch('/api/v1/voice/speak', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ speech_text: text, voice_id: "aarti_hi_customer" }),
      });
      if (res.ok) {
        const blob = await res.blob();
        const url = URL.createObjectURL(blob);
        const audio = new Audio(url);
        audioRef.current = audio;
        setMicStatus('speaking');
        audio.onended = () => {
          URL.revokeObjectURL(url);
          setMicStatus('idle');
        };
        await audio.play();
        return;
      }
    } catch {
      // Fall back to browser Web Speech API
    }

    if ('speechSynthesis' in window) {
      const utter = new SpeechSynthesisUtterance(text);
      utter.lang = navigator.language || 'en-IN';
      utter.rate = 1.0;
      utter.onstart = () => setMicStatus('speaking');
      utter.onend = () => setMicStatus('idle');
      window.speechSynthesis.speak(utter);
    }
  }, []);

  const sendEvent = useCallback(
    async (payload: { type: string; text?: string; action?: string; pending_action_id?: string; value?: string }) => {
      if (!sessionId) return;
      const turnId = typeof crypto?.randomUUID === 'function' ? crypto.randomUUID() : Math.random().toString(36).substring(2);
      latestTurnRef.current = turnId;
      setLoading(true);
      setMicStatus('processing');

      if (payload.type === 'text' && payload.text) {
        setMessages((prev) => [...prev, { id: `u-${turnId}`, role: 'user', text: payload.text! }]);
      }

      try {
        const res = await fetch(`/api/v1/voice/sessions/${sessionId}/events`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Idempotency-Key': turnId,
          },
          body: JSON.stringify({ turn_id: turnId, ...payload }),
        });
        const data: TurnResponse = await res.json();
        if (latestTurnRef.current !== turnId) return;
        if (data.demo_mode !== undefined) setDemoMode(data.demo_mode);
        setMessages((prev) => [
          ...prev,
          { id: `a-${turnId}`, role: 'assistant', text: data.display_text, view: data.view },
        ]);
        setMicStatus('idle');
        speakText(data.speech_text);
      } catch {
        setMicStatus('idle');
      } finally {
        setLoading(false);
      }
    },
    [sessionId, speakText]
  );

  const sendAudioTurn = useCallback(
    async (audioBlob: Blob) => {
      if (!sessionId) return;
      const turnId = typeof crypto?.randomUUID === 'function' ? crypto.randomUUID() : Math.random().toString(36).substring(2);
      latestTurnRef.current = turnId;
      setLoading(true);
      setMicStatus('processing');

      const form = new FormData();
      form.append('session_id', sessionId);
      form.append('turn_id', turnId);
      form.append('audio', audioBlob, 'turn.webm');

      try {
        const res = await fetch('/api/v1/voice/turn', {
          method: 'POST',
          headers: { 'Idempotency-Key': turnId },
          body: form,
        });
        const data: TurnResponse = await res.json();
        if (latestTurnRef.current !== turnId) return;
        if (data.demo_mode !== undefined) setDemoMode(data.demo_mode);
        if (data.transcript) {
          setMessages((prev) => [...prev, { id: `u-${turnId}`, role: 'user', text: data.transcript }]);
        }
        setMessages((prev) => [
          ...prev,
          { id: `a-${turnId}`, role: 'assistant', text: data.display_text, view: data.view },
        ]);
        setMicStatus('idle');
        speakText(data.speech_text);
      } catch {
        setMicStatus('idle');
      } finally {
        setLoading(false);
      }
    },
    [sessionId, speakText]
  );

  const toggleMic = useCallback(async () => {
    if (audioRef.current) {
      audioRef.current.pause();
      audioRef.current = null;
    }
    if ('speechSynthesis' in window) {
      window.speechSynthesis.cancel();
    }

    if (micStatus === 'listening' && mediaRecorderRef.current) {
      mediaRecorderRef.current.stop();
      return;
    }

    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      const mr = new MediaRecorder(stream, { mimeType: 'audio/webm' });
      mediaRecorderRef.current = mr;
      chunksRef.current = [];
      setMicStatus('listening');
      setLiveTranscript('Recording...');

      mr.ondataavailable = (e) => {
        if (e.data.size > 0) chunksRef.current.push(e.data);
      };
      mr.onstop = () => {
        stream.getTracks().forEach((t) => t.stop());
        setLiveTranscript('');
        const blob = new Blob(chunksRef.current, { type: 'audio/webm' });
        if (blob.size > 0) {
          sendAudioTurn(blob);
        } else {
          setMicStatus('idle');
        }
      };
      mr.start();
    } catch {
      setMicStatus('idle');
      setMessages((prev) => [
        ...prev,
        {
          id: `mic-err-${Date.now()}`,
          role: 'assistant',
          text: 'Microphone permission denied. Please allow mic access or type below.',
        },
      ]);
    }
  }, [micStatus, sendAudioTurn]);

  return {
    messages,
    liveTranscript,
    micStatus,
    demoMode,
    loading,
    sendEvent,
    toggleMic,
    stopSpeaking,
  };
}

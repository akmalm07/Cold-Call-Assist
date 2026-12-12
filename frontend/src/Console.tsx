import { useEffect, useRef, useState } from "react";
import {
  ArrowRight, AudioLines, Check, ChevronDown, Circle, Copy, Delete, FileText, Mic, MicOff,
  Phone, PhoneCall, PhoneOff, ShieldCheck, Sparkles, Square, Waves,
} from "lucide-react";
import type { Call, Calling, Segment } from "./lib/api";
import { exampleScript, sampleSegments } from "./lib/demo";

const keys = [["1", ""], ["2", "ABC"], ["3", "DEF"], ["4", "GHI"], ["5", "JKL"], ["6", "MNO"], ["7", "PQRS"], ["8", "TUV"], ["9", "WXYZ"], ["*", ""], ["0", "+"], ["#", ""]];

export function titleOf(call: Call) { return call.name || phoneLabel(call.number); }

export function elapsed(start: string | undefined, now: number) {
  const total = start ? Math.max(0, Math.floor((now - Date.parse(start)) / 1000)) : 0;
  return `${String(Math.floor(total / 60)).padStart(2, "0")}:${String(total % 60).padStart(2, "0")}`;
}

export function phoneLabel(number: string) {
  return number.replace(/^\+1(\d{3})(\d{3})(\d{4})$/, "+1 ($1) $2-$3");
}

type DialerProps = {
  demo: boolean; calling?: Calling; call?: Call; live: boolean; busy: boolean; muted: boolean; now: number;
  name: string; number: string; objective: string; setName: (value: string) => void; setNumber: (value: string) => void;
  setObjective: (value: string) => void; start: () => void; end: () => void; capture: (enabled: boolean) => void;
  mute: () => void; review: () => void;
};

export function Dialer({ demo, calling, call, live, busy, muted, now, name, number, objective, setName, setNumber, setObjective, start, end, capture, mute, review }: DialerProps) {
  const [confirm, setConfirm] = useState(false);
  useEffect(() => { setConfirm(false); }, [call?.id]);
  const ready = demo || calling?.voice;
  const isRecording = call?.capture === "recording";
  const canStop = isRecording || call?.capture === "starting" || call?.capture === "error";

  return <section className="panel dialer" aria-label="Dialer">
    <header className="panel-heading dialer-heading"><span className="tile"><Phone size={20} /></span><div><h2>Dialer</h2><p>Place an outbound call</p></div></header>
    {live && call ? <div className="ongoing">
      <div className="caller-identity"><div className="call-orb"><PhoneCall size={25} /></div><h3>{titleOf(call)}</h3><p>{phoneLabel(call.number)}</p><span className={call.status === "connected" ? "mode-chip connected" : "mode-chip"}><span className="status-dot" />{call.status === "connected" ? `Connected · ${elapsed(call.connectedAt, now)}` : "Dialing…"}</span></div>
      {call.status === "connected" && <div className="consent-box">
        {isRecording && <div className="recording-status" role="status"><span className="status-dot" /> Recording and transcribing</div>}
        {call.capture === "off" && <label className="checkbox"><input type="checkbox" checked={confirm} onChange={(event) => setConfirm(event.target.checked)} /> I have permission to record and transcribe this call.</label>}
        {call.capture === "stopped" ? <p className="muted small">Recording and transcription stopped.</p> : <button className="button quiet capture-button" disabled={busy || (!canStop && !confirm)} type="button" onClick={() => capture(!canStop)}>{canStop ? <Square size={15} /> : <Circle size={15} />}{canStop ? "Stop capture" : "Start recording"}</button>}
      </div>}
      {call.issue && <p className="error" role="alert">{call.issue}</p>}
      <div className="call-controls"><button type="button" className="button quiet" disabled={call.status !== "connected"} aria-pressed={muted} onClick={mute}>{muted ? <MicOff size={18} /> : <Mic size={18} />} {muted ? "Unmute" : "Mute"}</button><button type="button" className="button danger" onClick={end} disabled={busy}><PhoneOff size={18} /> End call</button></div>
    </div> : <form className="dial-form" onSubmit={(event) => { event.preventDefault(); start(); }}>
      <label className="number-label" htmlFor="destination">Phone number</label>
      <div className="number-field"><span className="country-code" aria-hidden="true"><Phone size={16} /></span><input id="destination" type="tel" autoComplete="tel" placeholder="+1 (415) 555-0136" value={number} maxLength={24} onChange={(event) => setNumber(event.target.value)} /><button className="icon-button backspace" title="Delete digit" aria-label="Delete digit" type="button" onClick={() => setNumber(number.slice(0, -1))} disabled={!number}><Delete size={19} /></button></div>
      <div className="keypad" role="group" aria-label="Dial pad">
        {keys.map(([key, letters]) => <button type="button" key={key} onClick={() => {
          if (key === "0" && !number) setNumber("+");
          else if (number.length < 24) setNumber(number + key);
        }}><span>{key}</span>{letters && <small aria-hidden="true">{letters}</small>}</button>)}
      </div>
      <details className="call-details"><summary><span>Contact & call objective</span><ChevronDown size={15} /></summary><div className="call-fields"><label>Contact name<input value={name} onChange={(event) => setName(event.target.value)} maxLength={120} placeholder="e.g. Jordan Lee" /></label><label>Call objective<textarea rows={2} value={objective} maxLength={1200} onChange={(event) => setObjective(event.target.value)} placeholder="e.g. Learn how the team handles follow-ups" /></label></div></details>
      <button className="button primary start" type="submit" disabled={busy || !ready}><Phone size={18} /> {busy ? "Getting ready…" : "Start call"}</button>
      <div className="dial-foot"><ShieldCheck size={15} />{demo ? "Practice calls use sample conversations" : ready ? `Caller ID ${phoneLabel(calling?.number ?? "")}` : "Connect Telnyx to place a live call"}</div>
      {call?.endedAt && <button type="button" className="text-button review-link" onClick={review}>Review last call <ArrowRight size={15} /></button>}
      {call?.issue && <p className="error" role="alert">{call.issue}</p>}
    </form>}
  </section>;
}

const bars = [10, 23, 15, 41, 67, 30, 54, 79, 37, 17, 46, 65, 26, 38, 13, 23, 9];

export function ScriptPanel({ call, demo }: { call?: Call; demo: boolean }) {
  const [copied, setCopied] = useState(false);
  const script = call?.suggestion || (demo ? exampleScript : "Open with a quick introduction and ask if now is a good time to talk.");
  useEffect(() => { setCopied(false); }, [script]);
  const coaching = call?.status === "connected" && call.capture === "recording";
  const aiSuggestion = call?.suggestionBy && !["playbook", "demo"].includes(call.suggestionBy);
  const response = call?.suggestionSource || (demo && script !== exampleScript);
  return <section className="script-panel" aria-label="Live script">
    <header className="script-heading"><span className="tile on-dark"><Sparkles size={20} /></span><div><h2>Live script</h2><p>{coaching ? "Updating from the conversation" : "Suggested words for your next move"}</p></div><span className="script-state"><span className="status-dot" />{coaching ? "Listening" : call?.status === "ended" ? "Call ended" : "Standby"}</span></header>
    <div className="signal" aria-hidden="true">{bars.map((height, index) => <i key={index} style={{ height: `${height}%` }} />)}</div>
    <div className="script-body"><span className="script-label">{aiSuggestion ? "AI suggestion" : response ? "Suggested response" : "Opening line"}</span><blockquote aria-live="polite">“{script}”</blockquote></div>
    <button type="button" className="copy-script" onClick={() => { void navigator.clipboard.writeText(script).then(() => setCopied(true)).catch(() => setCopied(false)); }} aria-label={copied ? "Script copied" : "Copy script"}>{copied ? <Check size={16} /> : <Copy size={16} />} {copied ? "Copied" : "Copy script"}</button>
  </section>;
}

export function Transcript({ segments, call, demo, review = false }: { segments: Segment[]; call?: Call; demo: boolean; review?: boolean }) {
  const preview = demo && !call;
  const items = preview ? sampleSegments(0, 2) : segments;
  const viewport = useRef<HTMLDivElement>(null);
  const atBottom = useRef(true);
  useEffect(() => { if (!review && atBottom.current && viewport.current) viewport.current.scrollTop = viewport.current.scrollHeight; }, [segments.length, review]);
  return <section className="panel transcript-panel" aria-label={review ? "Transcript" : "Live transcript"}>
    <header className="panel-heading transcript-heading"><span className="tile neutral"><FileText size={19} /></span><div><h2>{review ? "Transcript" : "Live transcript"}</h2><p>{review ? "Finalized conversation segments" : "Follow both sides of the conversation"}</p></div>{preview && <span className="example-chip">Example</span>}{call?.capture === "recording" && <span className="example-chip capturing"><span className="status-dot" /> Recording</span>}</header>
    {items.length ? <div className={review ? "transcript-lines review-lines" : "transcript-lines"} ref={viewport} tabIndex={0} onScroll={(event) => {
      const target = event.currentTarget;
      atBottom.current = target.scrollHeight - target.clientHeight - target.scrollTop < 40;
    }}>
      {items.map((segment) => <div className="transcript-line" key={segment.id}><span className={`speaker-icon ${segment.speaker === "You" ? "agent" : "prospect"}`}>{segment.speaker === "You" ? <Mic size={15} /> : <AudioLines size={15} />}</span><div><div className="speaker-meta"><strong>{segment.speaker}</strong><time>{elapsed(preview ? new Date(0).toISOString() : call?.connectedAt, Date.parse(segment.heardAt))}</time></div><p>{segment.text}</p></div></div>)}
    </div> : <div className="transcript-empty"><Waves size={27} /><p>{call?.capture === "recording" ? "Waiting for speech…" : review ? "No transcript was captured for this call." : "Start recording during a call to see the transcript here."}</p></div>}
  </section>;
}

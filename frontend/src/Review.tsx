import { useEffect, useRef, useState } from "react";
import { ArrowRight, Check, ClipboardList, Headphones, MessageSquare, Send } from "lucide-react";
import { api, type Call, type CallDetail } from "./lib/api";
import { elapsed, phoneLabel, titleOf, Transcript } from "./Console";

const outcomes = ["Qualified", "Callback", "Not interested", "No answer", "Voicemail", "Other"];

export function CallReview({ detail, demo, save, message }: { detail: CallDetail; demo: boolean; save: (detail: CallDetail) => void; message: () => void }) {
  const { call } = detail;
  const [outcome, setOutcome] = useState(call.outcome);
  const [notes, setNotes] = useState(call.notes);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  return <div className="review-grid">
    <section className="panel review-summary">
      <div className="panel-heading"><span className="tile"><ClipboardList size={20} /></span><div><h2>{titleOf(call)}</h2><p>{phoneLabel(call.number)} · {elapsed(call.connectedAt, call.endedAt ? Date.parse(call.endedAt) : Date.now())}</p></div></div>
      {call.objective && <div className="review-block"><h3>Call objective</h3><p>{call.objective}</p></div>}
      <div className="review-block"><h3>Conversation takeaway</h3><p>{call.recap || "No transcript takeaway was captured."}</p>{call.nextStep && <p><strong>Next step</strong> {call.nextStep}</p>}</div>
      <form className="review-form" onSubmit={async (event) => {
        event.preventDefault();
        setError(""); setNotice(""); setBusy(true);
        try {
          if (!demo) await api.review(call.id, outcome, notes);
          save({ ...detail, call: { ...call, outcome, notes: notes.trim() } });
          setNotice("Notes saved");
        } catch (reason) { setError(reason instanceof Error ? reason.message : "Could not save your notes."); }
        finally { setBusy(false); }
      }}>
        <label>Outcome<select value={outcome} onChange={(event) => setOutcome(event.target.value)}><option value="">Select an outcome</option>{outcomes.map((choice) => <option key={choice}>{choice}</option>)}</select></label>
        <label>Call notes<textarea rows={4} maxLength={12000} value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="What did you learn?" /></label>
        <div className="review-actions"><button className="button primary" type="submit" disabled={busy}>Save notes</button>{call.status === "ended" && <button className="button quiet" type="button" onClick={message}>Text follow-up <ArrowRight size={15} /></button>}</div>
        {notice && <span className="success" role="status"><Check size={16} /> {notice}</span>}{error && <p className="error" role="alert">{error}</p>}
      </form>
    </section>
    <div className="review-right">
      <section className="panel recording-panel"><div className="panel-heading"><span className="tile neutral"><Headphones size={19} /></span><div><h2>Recording</h2><p>{call.hasRecording ? "Listen to the saved call audio" : demo ? "Practice calls contain sample text." : call.consentAt ? "Recording may still be processing." : "Recording was not started."}</p></div></div>{call.hasRecording && <audio className="playback" controls preload="none" src={api.recording(call.id)} />}</section>
      <Transcript segments={detail.transcript} call={call} demo={demo} review />
    </div>
  </div>;
}

export function Messages({ demo, ready, detail, entries, pick, save }: { demo: boolean; ready: boolean; detail?: CallDetail; entries: Call[]; pick: (id: string) => void; save: (detail: CallDetail) => void }) {
  const [text, setText] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const requestID = useRef("");
  const selection = useRef(detail?.call.id);
  useEffect(() => { selection.current = detail?.call.id; }, [detail?.call.id]);
  return <section className="panel messages-panel">
    <div className="panel-heading"><span className="tile"><MessageSquare size={19} /></span><div><h2>Follow-up SMS</h2><p>{demo ? "Practice messages stay in this browser." : "Messages are sent from your Telnyx number."}</p></div></div>
    <form className="review-form" onSubmit={async (event) => {
      event.preventDefault();
      if (!detail || !confirmed || !text.trim()) return;
      setError(""); setNotice(""); setBusy(true);
      const id = requestID.current || crypto.randomUUID();
      requestID.current = id;
      try {
        const sent = demo ? { id, text: text.trim(), status: "Simulated", createdAt: new Date().toISOString() } : await api.send(detail.call.id, { id, text: text.trim(), confirmed });
        save({ ...detail, messages: [sent, ...detail.messages.filter((entry) => entry.id !== sent.id)] });
        if (selection.current === detail.call.id) {
          setText(""); setConfirmed(false);
          setNotice(demo ? "Practice message saved" : `Message status: ${sent.status}`);
        }
        requestID.current = "";
      } catch (reason) {
        setError(reason instanceof Error ? reason.message : "Could not send your message.");
        if (!demo) await api.call(detail.call.id).then(save).catch(() => undefined);
      } finally { setBusy(false); }
    }}>
      <label>Recipient<select value={detail?.call.id ?? ""} disabled={busy} onChange={(event) => {
        if (!event.target.value) return;
        setText(""); setError(""); setNotice(""); setConfirmed(false); requestID.current = ""; pick(event.target.value);
      }}><option value="" disabled>{entries.length ? "Select a completed call" : "No completed calls yet"}</option>{entries.map((entry) => <option value={entry.id} key={entry.id}>{titleOf(entry)} · {phoneLabel(entry.number)}</option>)}</select></label>
      <label>Message<textarea rows={5} value={text} onChange={(event) => { setText(event.target.value); requestID.current = ""; }} maxLength={1600} disabled={!detail || busy} placeholder="Write a short follow-up…" /></label>
      <label className="checkbox"><input type="checkbox" checked={confirmed} disabled={!detail || busy} onChange={(event) => setConfirmed(event.target.checked)} /> I have permission to text this contact.</label>
      <div><button className="button primary" disabled={!ready || !detail || !confirmed || !text.trim() || busy} type="submit"><Send size={16} />{busy ? "Sending…" : "Send SMS"}</button></div>
      {!ready && <p className="muted">SMS is unavailable for this account.</p>}
      {notice && <p className="success" role="status"><Check size={16} />{notice}</p>}{error && <p className="error" role="alert">{error}</p>}
    </form>
    {Boolean(detail?.messages.length) && <div className="message-history"><h3>Message history</h3>{detail?.messages.map((entry) => <article key={entry.id}><div><span className="outcome">{entry.status}</span><time>{new Date(entry.createdAt).toLocaleString()}</time></div><p>{entry.text}</p></article>)}</div>}
  </section>;
}

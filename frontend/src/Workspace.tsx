import { useEffect, useRef, useState } from "react";
import {
  ArrowDownLeft, ArrowLeft, ArrowRight, AudioLines, Cable, ChevronDown, CircleHelp, Clock3,
  History, LayoutPanelTop, LogIn, LogOut, MessageSquare, Phone, Settings2,
} from "lucide-react";
import { api, type Call, type CallDetail, type Calling, type User } from "./lib/api";
import { demoCall, demoHistory, demoNumber, sampleSegments, savePractice, scenario } from "./lib/demo";
import { connectPhone } from "./lib/phone";
import { Dialer, ScriptPanel, Transcript, elapsed, phoneLabel, titleOf } from "./Console";
import { CallReview, Messages } from "./Review";

type Page = "Call console" | "Call history" | "Messages" | "Settings";
const navigation = [
  { label: "Call console", icon: LayoutPanelTop }, { label: "Call history", icon: History },
  { label: "Messages", icon: MessageSquare }, { label: "Settings", icon: Settings2 },
] as const;

type Props = { user: User | null; onSignIn: () => void; onSignOut: () => Promise<void> };

function message(error: unknown) {
  return error instanceof Error ? error.message : "Something went wrong. Try again.";
}

export default function Workspace({ user, onSignIn, onSignOut }: Props) {
  const demo = !user;
  const [page, setPage] = useState<Page>("Call console");
  const [practice, setPractice] = useState<CallDetail[]>(() => demo ? demoHistory() : []);
  const [calls, setCalls] = useState<Call[]>([]);
  const [calling, setCalling] = useState<Calling>();
  const [active, setActive] = useState<CallDetail>();
  const [selected, setSelected] = useState<CallDetail>();
  const [number, setNumber] = useState("");
  const [name, setName] = useState("");
  const [objective, setObjective] = useState("");
  const [busy, setBusy] = useState(false);
  const [muted, setMuted] = useState(false);
  const [error, setError] = useState("");
  const [now, setNow] = useState(Date.now);
  const [loading, setLoading] = useState(!demo);
  const sound = useRef<HTMLAudioElement>(null);
  const phone = useRef<Awaited<ReturnType<typeof connectPhone>> | null>(null);
  const selectedId = useRef("");

  const history = demo ? practice.map((entry) => entry.call) : calls;
  const call = active?.call;
  const live = call?.status === "dialing" || call?.status === "connected";

  useEffect(() => {
    if (demo) return;
    let stale = false;
    Promise.all([api.calling(), api.calls()]).then(async ([settings, entries]) => {
      if (stale) return;
      setCalling(settings);
      setCalls(entries);
      const current = entries.find((entry) => entry.status === "dialing" || entry.status === "connected");
      if (current) {
        const detail = await api.call(current.id);
        if (!stale) setActive(detail);
      }
    }).catch((reason) => { if (!stale) setError(message(reason)); }).finally(() => { if (!stale) setLoading(false); });
    return () => { stale = true; phone.current?.stop(); };
  }, [demo]);

  useEffect(() => {
    if (!call || !live) return;
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(timer);
  }, [call?.id, live]);

  useEffect(() => {
    if (!active || !demo || active.call.status !== "dialing") return;
    const timer = window.setTimeout(() => {
      setActive({ ...active, call: { ...active.call, status: "connected", connectedAt: new Date().toISOString() } });
    }, 750);
    return () => window.clearTimeout(timer);
  }, [demo, active?.call.id, active?.call.status]);

  useEffect(() => {
    if (!demo || call?.capture !== "recording" || !call.consentAt || call.status !== "connected") return;
    const started = Date.parse(call.consentAt);
    function nextLine() {
      const count = Math.min(scenario.length, 1 + Math.floor((Date.now() - started) / 6000));
      setActive((current) => {
        if (!current || current.call.capture !== "recording" || current.transcript.length >= count) return current;
        const transcript = sampleSegments(started, count);
        const latest = [...transcript].reverse().find((segment) => segment.speaker === "Prospect");
        return { ...current, transcript, call: {
          ...current.call, suggestion: scenario[count - 1].script, recap: latest?.text ?? "",
          nextStep: count === scenario.length ? "Send a short example and confirm a time on Thursday afternoon." : "",
        } };
      });
    }
    nextLine();
    const timer = window.setInterval(nextLine, 750);
    return () => window.clearInterval(timer);
  }, [demo, call?.capture, call?.consentAt, call?.status]);

  useEffect(() => {
    if (demo || !call?.id) return;
    const id = call.id;
    let stopped = false;
    let timer: number;
    const started = Date.now();
    async function poll() {
      let interval = 1200;
      try {
        const detail = await api.call(id);
        if (stopped) return;
        setActive((current) => current?.call.id === id ? detail : current);
        if (selectedId.current === id) setSelected(detail);
        if (detail.call.endedAt) {
          phone.current?.stop();
          phone.current = null;
          setCalls((current) => [detail.call, ...current.filter((entry) => entry.id !== id)]);
          if (Date.now() - Date.parse(detail.call.endedAt) > 45000) return;
          interval = 2500;
        }
      } catch (error) {
        if (stopped) return;
        if (Date.now() - started > 3000) setError(message(error));
        interval = 3000;
      }
      if (!stopped) timer = window.setTimeout(poll, interval);
    }
    timer = window.setTimeout(poll, 900);
    return () => { stopped = true; window.clearTimeout(timer); };
  }, [demo, call?.id]);

  function navigate(next: Page) {
    selectedId.current = "";
    setSelected(undefined);
    setError("");
    setPage(next);
    window.scrollTo(0, 0);
  }

  function storePractice(detail: CallDetail) {
    setPractice((current) => {
      const next = [detail, ...current.filter((entry) => entry.call.id !== detail.call.id)].slice(0, 100);
      savePractice(next);
      return next;
    });
  }

  async function startCall() {
    const destination = number.replace(/[\s().-]/g, "") || (demo ? demoNumber : "");
    if (!/^\+[1-9]\d{7,14}$/.test(destination)) { setError("Enter a number with its country code, for example +1 415 555 0136."); return; }
    setError("");
    setMuted(false);
    if (demo) {
      setActive({ call: demoCall(name.trim() || "Practice prospect", destination, objective.trim()), transcript: [], messages: [] });
      return;
    }
    if (!calling?.voice || !sound.current) return;
    setBusy(true);
    let microphone: MediaStream | undefined;
    let created: Call | undefined;
    try {
      if (!navigator.mediaDevices?.getUserMedia) throw new Error("Live browser calls need HTTPS or localhost.");
      microphone = await navigator.mediaDevices.getUserMedia({ audio: true });
      const result = await api.dial({ name: name.trim(), number: destination, objective: objective.trim() });
      const id = result.call.id;
      created = result.call;
      setActive({ call: result.call, transcript: [], messages: [] });
      phone.current = await connectPhone({ id, number: destination, from: result.from, token: result.token }, microphone, sound.current, () => {
        void api.end(id).catch(() => undefined);
      });
    } catch (reason) {
      microphone?.getTracks().forEach((track) => track.stop());
      if (created) await api.end(created.id).catch(() => undefined);
      setError(reason instanceof DOMException && reason.name === "NotAllowedError" ? "Allow microphone access in your browser to place the call." : message(reason));
    } finally { setBusy(false); }
  }

  async function endCall() {
    if (!active) return;
    setError("");
    if (demo) {
      const ended: CallDetail = { ...active, call: { ...active.call, status: "ended", capture: active.call.consentAt ? "stopped" : "off", endedAt: new Date().toISOString() } };
      setActive(ended);
      storePractice(ended);
      return;
    }
    setBusy(true);
    phone.current?.stop();
    phone.current = null;
    try { await api.end(active.call.id); setActive(await api.call(active.call.id)); }
    catch (reason) { setError(message(reason)); }
    finally { setBusy(false); }
  }

  async function setCapture(enabled: boolean) {
    if (!active) return;
    setError("");
    if (demo) {
      setActive({ ...active, call: { ...active.call, capture: enabled ? "recording" : "stopped", consentAt: enabled ? new Date().toISOString() : active.call.consentAt } });
      return;
    }
    setBusy(true);
    try { await api.capture(active.call.id, enabled, enabled); setActive(await api.call(active.call.id)); }
    catch (reason) { setError(message(reason)); }
    finally { setBusy(false); }
  }

  async function openCall(id: string, next: Page = "Call history") {
    navigate(next);
    selectedId.current = id;
    setLoading(true);
    try {
      const detail = demo ? practice.find((entry) => entry.call.id === id) : await api.call(id);
      if (selectedId.current === id) setSelected(detail);
    } catch (reason) { setError(message(reason)); }
    finally { setLoading(false); }
  }

  function refreshDetail(detail: CallDetail) {
    if (selectedId.current === detail.call.id) setSelected(detail);
    if (demo) storePractice(detail);
    else setCalls((current) => current.map((entry) => entry.id === detail.call.id ? detail.call : entry));
    if (call?.id === detail.call.id) setActive(detail);
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <button className="brand" type="button" onClick={() => navigate("Call console")}><span className="brand-icon"><AudioLines size={22} /></span><span>Cold Call <b>Assist</b></span></button>
        <span className="nav-label">Workspace</span>
        <nav aria-label="Workspace">
          {navigation.map(({ label, icon: Icon }) => <button type="button" key={label} aria-current={page === label ? "page" : undefined} className={page === label ? "nav-item current" : "nav-item"} onClick={() => navigate(label)}><Icon size={18} /><span>{label}</span>{page === label && <span className="nav-indicator" />}</button>)}
        </nav>
        <div className="sidebar-bottom">
          <button className="nav-item help-link" type="button" onClick={() => navigate("Settings")}><CircleHelp size={18} /><span>Connection help</span></button>
          <button type="button" className="profile" title={demo ? "Sign in" : "Workspace settings"} onClick={demo ? onSignIn : () => navigate("Settings")} disabled={Boolean(live && demo)}>
            <span className="profile-avatar">{demo ? "D" : (user.name || user.email).slice(0, 1).toUpperCase()}</span>
            <span className="profile-text"><b>{demo ? "Demo workspace" : user.name || user.email}</b><small>{demo ? "Practice mode" : "Personal workspace"}</small></span>
            <ChevronDown size={15} />
          </button>
        </div>
      </aside>
      <div className="app-main">
        <header className="topbar">
          <div className="breadcrumb"><span>Workspace</span><span className="slash">/</span><strong>{page}</strong></div>
          <div className="top-actions">
            <span className={demo ? "mode-chip demo-mode" : "mode-chip"}><span className="status-dot" />{demo ? "Demo mode" : calling?.voice ? "Telnyx connected" : "Live line offline"}</span>
            {demo ? <button className="button quiet top-sign" type="button" onClick={onSignIn} disabled={live}><LogIn size={16} /> Sign in</button> : <button className="button quiet top-sign" type="button" onClick={() => void onSignOut().catch((reason) => setError(message(reason)))} disabled={live}><LogOut size={16} /> Sign out</button>}
          </div>
        </header>
        <main className="content">
          <div className="page-heading">
            <div><h1>{page}</h1><p>{page === "Call console" ? "Dial, get live guidance, and keep track of every conversation." : page === "Call history" ? "Review recordings, transcripts, and notes from previous calls." : page === "Messages" ? "Send and track follow-up texts from your call history." : "Manage your workspace and check your Telnyx connection."}</p></div>
            {page === "Call console" && <span className="line-chip"><span className={demo || calling?.voice ? "line-dot available" : "line-dot"} />{demo ? "Practice line ready" : calling?.voice ? "Live line ready" : "Live line offline"}</span>}
          </div>
          {error && <p className="error" role="alert">{error}</p>}
          {page === "Call console" && <>
            <div className="console-grid">
              <Dialer {...{ demo, calling, call, live: Boolean(live), busy: busy || loading, muted, now, name, number, objective, setName, setNumber, setObjective }}
                start={() => void startCall()} end={() => void endCall()} capture={(enabled) => void setCapture(enabled)}
                mute={() => { phone.current?.mute(!muted); setMuted(!muted); }} review={() => { if (call) void openCall(call.id); }} />
              <div className="console-right"><ScriptPanel call={call} demo={demo} /><Transcript segments={active?.transcript ?? []} call={call} demo={demo} /></div>
            </div>
            <HistoryTable title="Recent calls" calls={history.slice(0, 3)} loading={loading} open={openCall} more={() => navigate("Call history")} />
          </>}
          {page === "Call history" && (selected ? <>
            <button className="text-button return" type="button" onClick={() => navigate("Call history")}><ArrowLeft size={16} /> All calls</button>
            <CallReview key={selected.call.id} detail={selected} demo={demo} save={refreshDetail} message={() => void openCall(selected.call.id, "Messages")} />
          </> : <HistoryTable title="All calls" calls={history} loading={loading} open={openCall} />)}
          {page === "Messages" && <Messages demo={demo} ready={demo || Boolean(calling?.sms)} detail={selected} entries={history.filter((entry) => entry.status === "ended")} pick={(id) => void openCall(id, "Messages")} save={refreshDetail} />}
          {page === "Settings" && <section className="panel settings-panel">
            <div className="panel-heading"><span className="tile"><Cable size={19} /></span><div><h2>Telnyx connection</h2><p>{demo ? "Your practice line simulates calls and texts." : "Connection settings are managed by your workspace administrator."}</p></div></div>
            <dl><div><dt>Outbound voice</dt><dd>{demo ? "Simulation" : calling?.voice ? "Enabled" : "Unavailable"}</dd></div><div><dt>Caller ID</dt><dd>{calling?.number ? phoneLabel(calling.number) : demo ? "Practice number" : "Unassigned"}</dd></div><div><dt>SMS follow-ups</dt><dd>{demo ? "Simulation" : calling?.sms ? "Enabled" : "Unavailable"}</dd></div><div><dt>Live script</dt><dd>{demo ? "Sample playbook" : calling?.ai ? "Telnyx AI Inference" : "Conversation playbook"}</dd></div></dl>
            {demo && <button className="button primary" type="button" onClick={onSignIn} disabled={live}><LogIn size={17} /> Sign in for live calling</button>}
          </section>}
        </main>
      </div>
      <audio ref={sound} autoPlay aria-label="Call audio" />
    </div>
  );
}

function HistoryTable({ title, calls, loading, open, more }: { title: string; calls: Call[]; loading: boolean; open: (id: string) => void; more?: () => void }) {
  return <section className="panel history-panel" aria-label={title}>
    <div className="history-heading"><div className="panel-heading"><span className="tile neutral"><History size={19} /></span><div><h2>{title}</h2><p>Pick a call to review the conversation.</p></div></div>{more && <button className="text-button" type="button" onClick={more}>View history <ArrowRight size={16} /></button>}</div>
    {calls.length ? <div className="table-scroll"><table><thead><tr><th>Contact</th><th>Outcome</th><th>Duration</th><th>When</th><th><span className="sr-only">Open details</span></th></tr></thead><tbody>
      {calls.map((entry, index) => <tr key={entry.id}><td><div className="contact"><span className={`contact-avatar color-${index % 3}`}>{entry.name ? entry.name.split(/\s+/).slice(0, 2).map((part) => part[0]).join("") : <Phone size={16} />}</span><div><b>{titleOf(entry)}</b><small>{phoneLabel(entry.number)}</small></div></div></td><td><span className={`outcome ${entry.outcome === "Qualified" ? "qualified" : entry.outcome === "Callback" ? "callback" : ""}`}>{entry.outcome || (entry.status === "ended" ? "Uncategorized" : entry.status)}</span></td><td className="time-cell">{elapsed(entry.connectedAt, entry.endedAt ? Date.parse(entry.endedAt) : Date.now())}</td><td>{new Date(entry.createdAt).toLocaleString([], { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" })}</td><td><button className="icon-button" title={`Open ${titleOf(entry)}`} aria-label={`Open ${titleOf(entry)}`} type="button" onClick={() => open(entry.id)}><ArrowDownLeft size={18} className="row-arrow" /></button></td></tr>)}
    </tbody></table></div> : <div className="empty-list"><Clock3 size={21} /><p>{loading ? "Loading calls…" : "Your calls will appear here after you dial."}</p></div>}
  </section>;
}

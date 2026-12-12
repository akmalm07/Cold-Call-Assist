import type { Call, CallDetail, Segment } from "./api";

export const demoNumber = "+14155550136";
export const exampleScript = "Hi, this is Alex. I know I’m catching you out of the blue. Do you have 30 seconds for me to tell you why I’m calling?";

export const scenario = [
  { speaker: "You", text: "Hi, this is Alex. Do you have 30 seconds for me to tell you why I’m calling?", script: exampleScript },
  { speaker: "Prospect", text: "I have a minute. We already use a tool for that, though.", script: "That makes sense. What’s working well with your current setup, and where does it still slow you down?" },
  { speaker: "You", text: "What’s working well with your current setup, and where does it still slow you down?", script: "That makes sense. What’s working well with your current setup, and where does it still slow you down?" },
  { speaker: "Prospect", text: "Follow-ups still fall through the cracks. Can you send me a short overview?", script: "Of course. What would be most useful for me to include in the overview?" },
  { speaker: "Prospect", text: "Just a quick example. I’d be happy to talk Thursday afternoon.", script: "I’ll send a quick example. What time on Thursday afternoon works for you?" },
];

export function sampleSegments(start: number, count: number): Segment[] {
  return scenario.slice(0, count).map(({ speaker, text }, index) => ({
    id: `segment-${index}`,
    speaker,
    text,
    heardAt: new Date(start + index * 6000).toISOString(),
  }));
}

export function demoCall(name: string, number: string, objective: string): Call {
  return {
    id: crypto.randomUUID(), name, number, objective, status: "dialing", capture: "off",
    outcome: "", notes: "", suggestion: exampleScript, suggestionBy: "demo", recap: "", nextStep: "",
    createdAt: new Date().toISOString(), hasRecording: false,
  };
}

const key = "cold-call-assist-practice-v1";

export function demoHistory(): CallDetail[] {
  try {
    const saved = localStorage.getItem(key);
    if (saved) return JSON.parse(saved) as CallDetail[];
  } catch { /* Storage may be unavailable in a private window. */ }
  return [
    { name: "Jordan Lee", number: "+14155550128", outcome: "Callback", minutes: 4, notes: "Send a short overview before the Thursday callback." },
    { name: "Taylor Morgan", number: "+14155550147", outcome: "Qualified", minutes: 3, notes: "Interested in improving the team’s follow-up process." },
    { name: "Casey Patel", number: "+14155550169", outcome: "No answer", minutes: 0, notes: "" },
  ].map((entry, index) => {
    const start = Date.now() - (index + 1) * 3600_000;
    const transcript = entry.minutes > 0 ? sampleSegments(start, 2) : [];
    return {
      call: {
        ...demoCall(entry.name, entry.number, ""), status: "ended", outcome: entry.outcome, notes: entry.notes,
        createdAt: new Date(start).toISOString(), endedAt: new Date(start + entry.minutes * 60_000).toISOString(),
        ...(entry.minutes ? { connectedAt: new Date(start).toISOString(), recap: transcript.at(-1)?.text ?? "" } : {}),
      },
      transcript, messages: [],
    };
  });
}

export function savePractice(history: CallDetail[]) {
  try { localStorage.setItem(key, JSON.stringify(history)); } catch { /* Keep the history in memory. */ }
}

export type User = {
  id: string;
  email: string;
  name: string;
};

type ApiError = {
  error?: string;
};

const apiURL = import.meta.env.VITE_API_URL ?? "http://localhost:8080/api/v1";

export type CallStatus = "dialing" | "connected" | "ended" | "failed";
export type CaptureStatus = "off" | "starting" | "recording" | "stopped" | "error";
export type Call = {
  id: string; name: string; number: string; objective: string; status: CallStatus; capture: CaptureStatus;
  outcome: string; notes: string; suggestion: string; suggestionBy: string; suggestionSource?: string; recap: string; nextStep: string;
  createdAt: string; connectedAt?: string; endedAt?: string; consentAt?: string; hasRecording: boolean; issue?: string;
};
export type Segment = { id: string; speaker: string; text: string; heardAt: string };
export type Message = { id: string; text: string; status: string; createdAt: string };
export type CallDetail = { call: Call; transcript: Segment[]; messages: Message[] };
export type Calling = { voice: boolean; sms: boolean; number: string; ai: boolean };

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(`${apiURL}${path}`, {
    ...init,
    credentials: "include",
    headers: {
      "content-type": "application/json",
      ...init.headers,
    },
  });

  if (!response.ok) {
    const body = (await response.json().catch(() => ({}))) as ApiError;
    throw new Error(body.error ?? "The request could not be completed.");
  }

  return response.status === 204 ? (undefined as T) : response.json();
}

export const api = {
  currentUser: () => request<User>("/users/me"),
  register: (input: { email: string; password: string; name: string; inviteCode?: string }) =>
    request<{ user: User }>("/auth/register", {
      method: "POST",
      body: JSON.stringify(input),
    }),
  signIn: (email: string, password: string) =>
    request<{ user: User }>("/auth/login", {
      method: "POST",
      body: JSON.stringify({ email, password }),
    }),
  signOut: () => request<void>("/auth/logout", { method: "POST" }),
  calling: () => request<Calling>("/calling"),
  calls: () => request<Call[]>("/calls"),
  call: (id: string) => request<CallDetail>(`/calls/${id}`),
  dial: (input: { name: string; number: string; objective: string }) =>
    request<{ call: Call; token: string; from: string }>("/calls", { method: "POST", body: JSON.stringify(input) }),
  capture: (id: string, enabled: boolean, confirmed: boolean) =>
    request<void>(`/calls/${id}/capture`, { method: "POST", body: JSON.stringify({ enabled, confirmed }) }),
  end: (id: string) => request<void>(`/calls/${id}/end`, { method: "POST" }),
  review: (id: string, outcome: string, notes: string) =>
    request<void>(`/calls/${id}/review`, { method: "POST", body: JSON.stringify({ outcome, notes }) }),
  send: (callId: string, input: { id: string; text: string; confirmed: boolean }) =>
    request<Message>(`/calls/${callId}/sms`, { method: "POST", body: JSON.stringify(input) }),
  recording: (id: string) => `${apiURL}/calls/${id}/recording`,
  deleteAccount: () => request<void>("/users/me", { method: "DELETE" }),
};

import { FormEvent, useEffect, useState } from "react";
import { AudioLines, ArrowLeft } from "lucide-react";

import { api, type User } from "./lib/api";
import Workspace from "./Workspace";

type Mode = "sign-in" | "register";

export default function App() {
  const [mode, setMode] = useState<Mode>("sign-in");
  const [user, setUser] = useState<User | null>(null);
  const [showAuth, setShowAuth] = useState(false);
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [inviteCode, setInviteCode] = useState("");
  const [error, setError] = useState("");
  const [isSubmitting, setIsSubmitting] = useState(false);

  useEffect(() => {
    api.currentUser().then(setUser).catch(() => undefined);
  }, []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setIsSubmitting(true);

    try {
      const response = mode === "sign-in"
        ? await api.signIn(email, password)
        : await api.register({ email, password, name, inviteCode });
      setUser(response.user);
      setShowAuth(false);
      setPassword("");
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "The request could not be completed.");
    } finally {
      setIsSubmitting(false);
    }
  }

  async function signOut() {
    await api.signOut();
    setUser(null);
    setPassword("");
  }

  if (!showAuth || user) {
    return <Workspace key={user?.id ?? "practice"} user={user} onSignIn={() => setShowAuth(true)} onSignOut={signOut} />;
  }

  const isRegistration = mode === "register";
  return (
    <main className="auth-layout">
      <section className="auth-card" aria-labelledby="auth-heading">
        <button className="text-button" type="button" onClick={() => { setShowAuth(false); setError(""); }}><ArrowLeft size={16} /> Practice workspace</button>
        <span className="brand-icon auth-mark"><AudioLines size={21} /></span>
        <h1 id="auth-heading">
          {isRegistration ? "Create your account" : "Welcome back"}
        </h1>
        <p className="muted">
          {isRegistration
            ? "Create a workspace for your calls and follow-ups."
            : "Sign in to continue to your workspace."}
        </p>

        <form onSubmit={submit}>
          {isRegistration && (
            <label>
              Name
              <input
                autoComplete="name"
                maxLength={120}
                onChange={(event) => setName(event.target.value)}
                required
                value={name}
              />
            </label>
          )}

          <label>
            Email
            <input
              autoComplete="email"
              onChange={(event) => setEmail(event.target.value)}
              required
              type="email"
              value={email}
            />
          </label>

          {isRegistration && <label>Workspace invite code<input autoComplete="off" value={inviteCode} onChange={(event) => setInviteCode(event.target.value)} placeholder="If your workspace requires one" /></label>}

          <label>
            Password
            <input
              autoComplete={isRegistration ? "new-password" : "current-password"}
              minLength={12}
              onChange={(event) => setPassword(event.target.value)}
              required
              type="password"
              value={password}
            />
            {isRegistration && <span className="hint">Use at least 12 characters.</span>}
          </label>

          {error && <p className="error" role="alert">{error}</p>}

          <button disabled={isSubmitting} type="submit">
            {isSubmitting ? "Working…" : isRegistration ? "Create account" : "Sign in"}
          </button>
        </form>

        <p className="switch-mode">
          {isRegistration ? "Already have an account?" : "New here?"}{" "}
          <button
            className="link-button"
            onClick={() => {
              setMode(isRegistration ? "sign-in" : "register");
              setError("");
            }}
            type="button"
          >
            {isRegistration ? "Sign in" : "Create an account"}
          </button>
        </p>
      </section>
    </main>
  );
}

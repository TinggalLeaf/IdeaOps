export type Session = {
  token: string;
  user: {
    id: string;
    name: string;
    email: string;
    role: "admin" | "member";
    initials: string;
    active: boolean;
    lastSeen: string;
  };
};

export const SESSION_KEY = "ideaops-session";

export function getSession(): Session | null {
  if (typeof window === "undefined") return null;
  const raw = window.localStorage.getItem(SESSION_KEY);
  if (!raw) return null;
  try {
    const session = JSON.parse(raw) as Session;
    return session.token && session.user ? session : null;
  } catch {
    window.localStorage.removeItem(SESSION_KEY);
    return null;
  }
}

export function setSession(session: Session) {
  window.localStorage.setItem(SESSION_KEY, JSON.stringify(session));
}

export function clearSession() {
  window.localStorage.removeItem(SESSION_KEY);
}

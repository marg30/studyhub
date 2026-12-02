import { useEffect, useMemo, useState } from "react";
import { createRoot } from "react-dom/client";
import { ManageView, ReportView } from "./admin";
import { ApiError, createApi, type Role, type User } from "./api";
import { GroupsView } from "./mentor";
import { StudentView } from "./student";
import { Card, Field, Form } from "./ui";

// sessionStorage: the token is forgotten when the tab closes.
const KEY = "studyhub-token";

const tabs: Record<Role, string[]> = {
  admin: ["Report", "Groups", "Manage"],
  mentor: ["Groups"],
  student: ["My work"],
};

function App() {
  const [token, setToken] = useState(() => sessionStorage.getItem(KEY) ?? "");
  const [user, setUser] = useState<User>();
  const [tab, setTab] = useState("");
  const [error, setError] = useState("");
  const api = useMemo(() => createApi(token), [token]);

  function signOut() {
    sessionStorage.removeItem(KEY);
    setToken("");
    setUser(undefined);
    setTab("");
  }

  useEffect(() => {
    if (!token) return;
    let stale = false;
    api<User>("GET", "/me").then(
      (u) => { if (!stale) { setUser(u); setError(""); } },
      (e: unknown) => {
        if (stale) return;
        if (e instanceof ApiError && e.status === 401) signOut();
        setError(e instanceof Error ? e.message : String(e));
      },
    );
    return () => { stale = true; };
  }, [api]);

  if (!user) {
    return (
      <main className="login">
        <h1>StudyHub</h1>
        <Card title="Sign in">
          <Form
            submit="Sign in"
            onSubmit={async ({ token: value }) => {
              const t = value!.trim();
              const u = await createApi(t)<User>("GET", "/me");
              sessionStorage.setItem(KEY, t);
              setToken(t);
              setUser(u);
              setError("");
            }}
          >
            <Field label="Access token"><input name="token" type="password" autoComplete="off" required /></Field>
          </Form>
          {error && <p className="error" role="alert">{error}</p>}
        </Card>
      </main>
    );
  }

  const current = tab || tabs[user.role][0];
  return (
    <>
      <header>
        <h1>StudyHub</h1>
        <nav>
          {tabs[user.role].map((t) => (
            <button key={t} aria-current={t === current ? "page" : undefined} onClick={() => setTab(t)}>{t}</button>
          ))}
        </nav>
        <span>{user.name} · {user.role}</span>
        <button onClick={signOut}>Sign out</button>
      </header>
      <main>
        {current === "Report" && <ReportView api={api} />}
        {current === "Groups" && <GroupsView api={api} />}
        {current === "Manage" && <ManageView api={api} />}
        {current === "My work" && <StudentView api={api} user={user} />}
      </main>
    </>
  );
}

createRoot(document.getElementById("root")!).render(<App />);

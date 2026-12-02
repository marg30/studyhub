import { useState } from "react";
import type { Api, Group, Session, Submission, User } from "./api";
import { Card, date, Field, Form, Loading, useLoad } from "./ui";

/** Group work for mentors and admins: reviews, assignments and attendance. */
export function GroupsView({ api }: { api: Api }) {
  const groups = useLoad(() => api<Group[]>("GET", "/groups"), "groups");
  const [chosen, setChosen] = useState(0);
  if (!groups.data) return <Loading error={groups.error} />;
  const group = groups.data.find((g) => g.id === chosen) ?? groups.data[0];
  if (!group) return <p className="muted">You are not in any group yet.</p>;
  return (
    <>
      <Field label="Group">
        <select value={group.id} onChange={(e) => setChosen(Number(e.target.value))}>
          {groups.data.map((g) => <option key={g.id} value={g.id}>{g.course_title} · {g.name}</option>)}
        </select>
      </Field>
      {/* The key resets forms and messages when the group changes. */}
      <GroupWork key={group.id} api={api} groupId={group.id} />
    </>
  );
}

function GroupWork({ api, groupId }: { api: Api; groupId: number }) {
  const base = `/groups/${groupId}`;
  const queue = useLoad(() => api<Submission[]>("GET", `${base}/pending`), base + "/pending");
  const [created, setCreated] = useState("");
  return (
    <>
      <Card title="Review queue">
        {!queue.data && <Loading error={queue.error} />}
        {queue.data?.length === 0 && <p className="muted">Nothing to review.</p>}
        {queue.data?.map((s) => (
          <article key={`${s.id}-${s.version}`}>
            <h3>{s.student_name} · {s.assignment_title} {s.late && <span className="badge">Late</span>}</h3>
            <blockquote>{s.content}</blockquote>
            <Form
              submit="Approve"
              extra={<button className="secondary" value="needs_changes">Ask for changes</button>}
              onSubmit={async ({ feedback }, choice) => {
                await api("POST", `/submissions/${s.id}/review`, {
                  version: s.version, status: choice || "approved", feedback,
                });
                queue.reload();
              }}
            >
              <Field label="Feedback"><input name="feedback" /></Field>
            </Form>
            <button type="button" className="link" onClick={queue.reload}>Reload queue</button>
          </article>
        ))}
      </Card>
      <Card title="New assignment">
        <Form
          submit="Create assignment"
          onSubmit={async ({ title, due }) => {
            setCreated("");
            await api("POST", `${base}/assignments`, { title, due_at: new Date(due!).toISOString() });
            setCreated(`“${title}” created.`);
          }}
        >
          <Field label="Title"><input name="title" required /></Field>
          <Field label="Due"><input name="due" type="datetime-local" required /></Field>
        </Form>
        {created && <p role="status">{created}</p>}
      </Card>
      <Attendance api={api} groupId={groupId} />
    </>
  );
}

function Attendance({ api, groupId }: { api: Api; groupId: number }) {
  const base = `/groups/${groupId}`;
  const sessions = useLoad(() => api<Session[]>("GET", `${base}/sessions`), base + "/sessions");
  const students = useLoad(() => api<User[]>("GET", `${base}/members`), base + "/members");
  const [chosen, setChosen] = useState(0);
  const session = sessions.data?.find((s) => s.id === chosen);
  return (
    <Card title="Study sessions">
      <Form
        submit="Add session"
        onSubmit={async ({ title, held }) => {
          const s = await api<Session>("POST", `${base}/sessions`, { title, held_at: new Date(held!).toISOString() });
          sessions.reload();
          setChosen(s.id);
        }}
      >
        <Field label="Title"><input name="title" required /></Field>
        <Field label="Starts"><input name="held" type="datetime-local" required /></Field>
      </Form>
      {!sessions.data && <Loading error={sessions.error} />}
      {sessions.data && sessions.data.length > 0 && (
        <Field label="Take attendance for">
          <select value={chosen} onChange={(e) => setChosen(Number(e.target.value))}>
            <option value={0}>Choose a session</option>
            {sessions.data.map((s) => <option key={s.id} value={s.id}>{s.title} · {date(s.held_at)}</option>)}
          </select>
        </Field>
      )}
      {session && students.data && <Roll key={session.id} api={api} sessionId={session.id} students={students.data} />}
      {students.error && <p className="error">{students.error}</p>}
    </Card>
  );
}

function Roll({ api, sessionId, students }: { api: Api; sessionId: number; students: User[] }) {
  const path = `/sessions/${sessionId}/attendance`;
  const present = useLoad(() => api<number[]>("GET", path), path);
  const [error, setError] = useState("");
  if (!present.data) return <Loading error={present.error} />;
  return (
    <ul className="roll">
      {students.map((u) => (
        <li key={u.id}>
          <span>{u.name}</span>
          {present.data!.includes(u.id) ? <span className="badge approved">Present</span> : (
            <button
              type="button"
              className="secondary"
              onClick={() => api("POST", path, { student_id: u.id }).then(
                () => { setError(""); present.reload(); },
                (e: Error) => setError(e.message),
              )}
            >
              Mark present
            </button>
          )}
        </li>
      ))}
      {error && <li className="error" role="alert">{error}</li>}
    </ul>
  );
}

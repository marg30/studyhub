import { useState } from "react";
import type { Api, Course, Group, Report, User } from "./api";
import { Stat } from "./student";
import { Card, Field, Form, Loading, Table, useLoad } from "./ui";

export function ReportView({ api }: { api: Api }) {
  const [days, setDays] = useState(14);
  const report = useLoad(() => api<Report>("GET", `/admin/report?inactive_days=${days}`), `report-${days}`);
  const r = report.data;
  return (
    <>
      <Field label="Count as inactive after">
        <select value={days} onChange={(e) => setDays(Number(e.target.value))}>
          {[7, 14, 30].map((d) => <option key={d} value={d}>{d} days</option>)}
        </select>
      </Field>
      {!r ? <Loading error={report.error} /> : (
        <>
          <div className="stats">
            <Stat label="Groups" value={`${r.groups.length}`} />
            <Stat label="Assignments" value={`${r.assignments.length}`} />
            <Stat label="Inactive students" value={`${r.inactive_students.length}`} />
          </div>
          <Card title="Participation by group">
            <Table
              head={["Group", "Students", "Participation"]}
              empty="No groups yet."
              rows={r.groups.map((g) => [
                g.name, g.students,
                <><meter value={g.participation} max={1} /> {Math.round(g.participation * 100)}%</>,
              ])}
            />
          </Card>
          <Card title="Submissions by assignment">
            <Table head={["Assignment", "Submitted", "Expected"]} empty="No assignments yet."
              rows={r.assignments.map((a) => [a.title, a.submitted, a.expected])} />
          </Card>
          <Card title="Reviews by mentor">
            <Table head={["Mentor", "Reviews"]} empty="No reviews yet."
              rows={r.reviews_by_mentor.map((m) => [m.name, m.reviews])} />
          </Card>
          <Card title="Inactive students">
            <Table head={["Name", "ID"]} empty="Everyone has been active."
              rows={r.inactive_students.map((u) => [u.name, u.id])} />
          </Card>
        </>
      )}
    </>
  );
}

export function ManageView({ api }: { api: Api }) {
  const users = useLoad(() => api<User[]>("GET", "/users"), "users");
  const courses = useLoad(() => api<Course[]>("GET", "/courses"), "courses");
  const groups = useLoad(() => api<Group[]>("GET", "/groups"), "all-groups");
  const [token, setToken] = useState<{ name: string; value: string }>();
  const error = users.error ?? courses.error ?? groups.error;
  if (!users.data || !courses.data || !groups.data) return <Loading error={error} />;
  return (
    <>
      <Card title="Register a person">
        <Form
          submit="Register"
          onSubmit={async ({ name, role, discord_id }) => {
            const res = await api<{ user: User; token: string }>("POST", "/users", { name, role, discord_id });
            setToken({ name: res.user.name, value: res.token });
            users.reload();
          }}
        >
          <Field label="Name"><input name="name" required /></Field>
          <Field label="Role">
            <select name="role"><option value="student">Student</option><option value="mentor">Mentor</option><option value="admin">Admin</option></select>
          </Field>
          <Field label="Discord ID (optional)"><input name="discord_id" /></Field>
        </Form>
        {token && (
          <p role="status">
            Token for {token.name}. Copy it now, it is not shown again: <code>{token.value}</code>
          </p>
        )}
      </Card>
      <Card title="New course">
        <Form submit="Create course" onSubmit={async ({ title }) => { await api("POST", "/courses", { title }); courses.reload(); }}>
          <Field label="Title"><input name="title" required /></Field>
        </Form>
      </Card>
      <Card title="New group">
        <Form
          submit="Create group"
          onSubmit={async ({ course, name }) => { await api("POST", `/courses/${course}/groups`, { name }); groups.reload(); }}
        >
          <Field label="Course">
            <select name="course" required>{courses.data.map((c) => <option key={c.id} value={c.id}>{c.title}</option>)}</select>
          </Field>
          <Field label="Group name"><input name="name" required /></Field>
        </Form>
      </Card>
      <Card title="Add a person to a group">
        <Form
          submit="Add to group"
          onSubmit={async ({ group, user }) => { await api("POST", `/groups/${group}/members`, { user_id: Number(user) }); }}
        >
          <Field label="Group">
            <select name="group" required>{groups.data.map((g) => <option key={g.id} value={g.id}>{g.course_title} · {g.name}</option>)}</select>
          </Field>
          <Field label="Person">
            <select name="user" required>{users.data.map((u) => <option key={u.id} value={u.id}>{u.name} ({u.role}, #{u.id})</option>)}</select>
          </Field>
        </Form>
      </Card>
    </>
  );
}

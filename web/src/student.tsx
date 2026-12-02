import type { Api, MyAssignment, Progress, Status, User } from "./api";
import { Card, date, Field, Form, Loading, useLoad } from "./ui";

const labels: Record<Status, string> = {
  pending: "Waiting for review",
  approved: "Approved",
  needs_changes: "Needs changes",
};

export function StudentView({ api, user }: { api: Api; user: User }) {
  const work = useLoad(() => api<MyAssignment[]>("GET", "/me/assignments"), "work");
  const progress = useLoad(() => api<Progress>("GET", `/students/${user.id}/progress`), "progress");
  if (!work.data || !progress.data) return <Loading error={work.error ?? progress.error} />;
  const p = progress.data;
  return (
    <>
      <div className="stats">
        <Stat label="Submitted" value={`${p.submitted} / ${p.assignments}`} />
        <Stat label="Approved" value={`${p.approved}`} />
        <Stat label="Late" value={`${p.late}`} />
        <Stat label="Sessions attended" value={`${p.sessions_attended} / ${p.sessions}`} />
      </div>
      {work.data.length === 0 && <p className="muted">No assignments yet.</p>}
      {work.data.map(({ assignment: a, submission: s }) => (
        <Card key={a.id} title={a.title}>
          <p className="muted">Due {date(a.due_at)}</p>
          {s && (
            <>
              <p><span className={`badge ${s.status}`}>{labels[s.status]}</span> {s.late && <span className="badge">Late</span>}</p>
              <blockquote>{s.content}</blockquote>
              {s.feedback && <p><strong>Feedback:</strong> {s.feedback}</p>}
            </>
          )}
          {s?.status !== "approved" && (
            <Form
              submit={s ? "Resubmit" : "Submit"}
              onSubmit={async ({ content }) => {
                await api("PUT", `/assignments/${a.id}/submission`, { content });
                work.reload();
                progress.reload();
              }}
            >
              <Field label="Your answer"><textarea name="content" rows={3} required /></Field>
            </Form>
          )}
        </Card>
      ))}
    </>
  );
}

export function Stat({ label, value }: { label: string; value: string }) {
  return <div className="stat"><strong>{value}</strong><span>{label}</span></div>;
}

import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from "react";

const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** Loads data when `key` changes and ignores answers that arrive too late. */
export function useLoad<T>(load: () => Promise<T>, key: string) {
  const [state, setState] = useState<{ key: string; data?: T; error?: string }>({ key });
  const [tick, setTick] = useState(0);
  useEffect(() => {
    let stale = false;
    load().then(
      (data) => { if (!stale) setState({ key, data }); },
      (e: unknown) => { if (!stale) setState({ key, error: message(e) }); },
    );
    return () => { stale = true; };
    // `load` is recreated on every render, so `key` stands in for its inputs.
  }, [key, tick]);
  const reload = useCallback(() => setTick((t) => t + 1), []);
  const current = state.key === key ? state : { key };
  return { data: current.data, error: current.error, reload };
}

export function Loading({ error }: { error?: string }) {
  return error ? <p className="error" role="alert">{error}</p> : <p className="muted">Loading…</p>;
}

export function Card({ title, children }: { title: string; children: ReactNode }) {
  return <section className="card"><h2>{title}</h2>{children}</section>;
}

/** A form that disables itself while sending and shows the server's error. */
export function Form(props: {
  submit: string;
  onSubmit: (fields: Record<string, string>, submitter: string) => Promise<void>;
  children: ReactNode;
  extra?: ReactNode;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function handle(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const fields: Record<string, string> = {};
    new FormData(form).forEach((value, key) => { fields[key] = String(value); });
    const button = (event.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null;
    setBusy(true);
    setError("");
    try {
      await props.onSubmit(fields, button?.value ?? "");
      form.reset();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <form onSubmit={handle}>
      {props.children}
      <div className="actions">
        <button disabled={busy}>{props.submit}</button>
        {props.extra}
      </div>
      {error && <p className="error" role="alert">{error}</p>}
    </form>
  );
}

export function Field({ label, children }: { label: string; children: ReactNode }) {
  return <label><span>{label}</span>{children}</label>;
}

export function Table({ head, rows, empty }: { head: string[]; rows: ReactNode[][]; empty: string }) {
  if (rows.length === 0) return <p className="muted">{empty}</p>;
  return (
    <div className="scroll">
      <table>
        <thead><tr>{head.map((h) => <th key={h}>{h}</th>)}</tr></thead>
        <tbody>
          {rows.map((cells, i) => <tr key={i}>{cells.map((c, j) => <td key={j}>{c}</td>)}</tr>)}
        </tbody>
      </table>
    </div>
  );
}

export const date = (iso: string) =>
  new Date(iso).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });

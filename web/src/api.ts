export type Role = "admin" | "mentor" | "student";
export type Status = "pending" | "approved" | "needs_changes";

export interface User { id: number; name: string; role: Role }
export interface Course { id: number; title: string }
export interface Group { id: number; course_id: number; name: string; course_title: string }
export interface Assignment { id: number; group_id: number; title: string; due_at: string }
export interface Submission {
  id: number;
  content: string;
  version: number;
  late: boolean;
  status: Status;
  feedback?: string;
  student_name?: string;
  assignment_title?: string;
}
export interface MyAssignment { assignment: Assignment; submission: Submission | null }
export interface Session { id: number; title: string; held_at: string }
export interface Progress {
  assignments: number; submitted: number; approved: number; late: number;
  sessions: number; sessions_attended: number;
}
export interface Report {
  assignments: { assignment_id: number; title: string; expected: number; submitted: number }[];
  groups: { group_id: number; name: string; students: number; participation: number }[];
  inactive_students: User[];
  reviews_by_mentor: { mentor_id: number; name: string; reviews: number }[];
}

export type Api = <T>(method: "GET" | "POST" | "PUT", path: string, body?: unknown) => Promise<T>;

export class ApiError extends Error {
  constructor(message: string, readonly status: number) { super(message); }
}

export function createApi(token: string): Api {
  return async <T,>(method: string, path: string, body?: unknown): Promise<T> => {
    const res = await fetch(path, {
      method,
      headers: { Authorization: `Bearer ${token}` },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const data: unknown = await res.json().catch(() => null);
    if (!res.ok) {
      const message = (data as { error?: string } | null)?.error ?? res.statusText;
      throw new ApiError(message, res.status);
    }
    return data as T;
  };
}

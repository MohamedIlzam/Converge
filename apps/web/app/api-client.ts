import { useCallback, useEffect, useState } from 'react';

export type Student = { id: number; email: string; emailVerified: boolean; name: string; university: string; skills: string[] };
export type Category = 'passion' | 'hackathon' | 'startup';
export type Relationship = '' | 'leader' | 'member' | 'invited' | 'pending' | 'accepted' | 'declined';
export type Project = {
  id: number;
  title: string;
  description: string;
  category: Category;
  visibility: 'public' | 'private';
  joinMode: 'instant' | 'approval';
  leaderId: number;
  leaderName: string;
  university: string;
  endsAt: string;
  memberCount: number;
  relationship: Relationship;
  open: boolean;
  skills: string[];
};

export type Application = Omit<Student, 'id' | 'email' | 'emailVerified'> & { studentId: number; note: string; status: string };
export type TeamMember = Omit<Student, 'email' | 'emailVerified'>;
export type Message = { id: number; author: string; body: string; nexus: boolean; createdAt: string };
export type Milestone = { id: number; title: string; dueDate: string | null; done: boolean };
export type Task = Milestone & { assigneeId: number | null; milestoneId: number | null; requiredSkill: string; suggestedAssigneeId: number | null };
export type SharedLink = { id: number; title: string; url: string };
export type Workspace = { members: TeamMember[]; tasks: Task[]; milestones: Milestone[]; links: SharedLink[] };

export const categories = {
  passion: { title: 'Passion project', days: 60, symbol: '✦' },
  hackathon: { title: 'Hackathon', days: 14, symbol: 'ϟ' },
  startup: { title: 'Startup', days: 90, symbol: '↗' },
};

export class RequestError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

export async function api<T = void>(
  path: string,
  options: { method?: 'POST' | 'PUT'; body?: unknown; signal?: AbortSignal } = {},
): Promise<T> {
  const { method, body, signal } = options;
  let response: Response;
  try {
    response = await fetch(`/api${path}`, {
      method, signal,
      cache: 'no-store',
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (error) {
    if (signal?.aborted) throw error;
    throw new RequestError(0, 'Could not reach Converge. Check your connection and try again.');
  }
  if (!response.ok) {
    const data = await response.json().catch(() => null);
    throw new RequestError(response.status, data?.error ?? 'This request could not be completed.');
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

export function useResource<T>(path: string | null) {
  const [state, setState] = useState<{ path: string; data?: T; error?: string }>();
  const [revision, setRevision] = useState(0);
  const refresh = useCallback(() => setRevision((value) => value + 1), []);
  useEffect(() => {
    if (!path) return;
    const controller = new AbortController();
    api<T>(path, { signal: controller.signal })
      .then((data) => setState({ path, data }))
      .catch((error: Error) => {
        if (!controller.signal.aborted) setState({ path, error: error.message });
      });
    return () => controller.abort();
  }, [path, revision]);

  return { ...((path && state?.path === path) ? state : null), refresh };
}

export function formValues(form: HTMLFormElement) {
  return Object.fromEntries(new FormData(form)) as Record<string, string>;
}

export function tags(value: string) {
  return value.split(',').map((item) => item.trim()).filter(Boolean);
}

export function formatDate(value: string) {
  return new Intl.DateTimeFormat('en-LK', { dateStyle: 'medium', timeZone: 'Asia/Colombo' }).format(new Date(value));
}

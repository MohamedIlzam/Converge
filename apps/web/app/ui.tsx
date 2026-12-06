'use client';

import { useState, type ReactNode } from 'react';

export function Notice({ children }: { children?: ReactNode }) {
  if (!children) return null;
  return <p className="notice" role="alert">{children}</p>;
}

export function Panel({ title, children }: { title: string; children: ReactNode }) {
  return <section className="panel"><h2>{title}</h2>{children}</section>;
}

export function useAction() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  async function run(action: () => Promise<void>, confirmation = '') {
    if (busy) return;
    setBusy(true);
    setError('');
    setSuccess('');
    try {
      await action();
      setSuccess(confirmation);
    } catch (error) {
      setError(error instanceof Error ? error.message : 'This action could not be completed.');
    } finally {
      setBusy(false);
    }
  }
  return { busy, error, success, run };
}

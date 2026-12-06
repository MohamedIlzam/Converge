'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import { api, type Student } from './api-client';
import { Notice, Panel, useAction } from './ui';

export function VerifyEmail({ user, onVerified }: {
  user: Student | null | undefined;
  onVerified: (user: Student) => void;
}) {
  const [token, setToken] = useState('');
  const action = useAction();

  useEffect(() => {
    function readFragment() {
      setToken(window.location.hash.slice(1));
    }
    readFragment();
    window.addEventListener('hashchange', readFragment);
    return () => window.removeEventListener('hashchange', readFragment);
  }, []);

  function send() {
    void action.run(() => api('/auth/email/request', { method: 'POST' }), 'Check your inbox for a verification link.');
  }

  function verify() {
    void action.run(async () => {
      const updated = await api<Student>('/auth/email/verify', { method: 'POST', body: { token } });
      window.history.replaceState(window.history.state, '', window.location.pathname);
      setToken('');
      onVerified(updated);
    });
  }

  if (user === undefined) return <p role="status">Loading your account…</p>;
  if (!user) return <Panel title="Sign in to verify your email">
    {token ? <>
      <p>Sign in with the address that received this link, then return to this tab.</p>
      <a className="button primary" href="/signin" target="_blank" rel="noopener">Sign in in a new tab</a>
      <button className="button secondary" onClick={() => window.location.reload()}>Continue after signing in</button>
    </> : <Link className="button primary" href="/signin">Sign in</Link>}
  </Panel>;
  if (user.emailVerified) return <Panel title="Email verified">
    <p>You can now start or join a project.</p>
    <Link className="button primary" href="/">Discover projects</Link>
  </Panel>;

  return <div className="form-page">
    <h1>Verify your email</h1>
    <section className="panel">
      <p>{token ? 'Confirm this email for your account' : 'Send a verification link to'} <strong>{user.email}</strong>.</p>
      <Notice>{action.error}</Notice>
      {action.success && <p className="success" role="status">{action.success}</p>}
      {token && <button className="button primary" disabled={action.busy} onClick={verify}>Confirm email</button>}
      <button className={`button ${token ? 'secondary' : 'primary'}`} disabled={action.busy} onClick={send}>
        {action.success || token ? 'Send a new link' : 'Send verification email'}
      </button>
    </section>
  </div>;
}

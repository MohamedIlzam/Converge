'use client';

import Link from 'next/link';
import { type FormEvent } from 'react';
import { api, categories, formValues, formatDate, useResource, type Application, type Project, type Student } from './api-client';
import { Notice, Panel, useAction } from './ui';
import { TeamWorkspace } from './workspace';

export function ProjectScreen({ projectId, user }: { projectId: string; user: Student | null | undefined }) {
  const path = `/projects/${projectId}`;
  const record = useResource<Project>(path);
  const action = useAction();
  const project = record.data;

  if (record.error) return <Notice>{record.error}</Notice>;
  if (!project) return <p role="status">Loading project…</p>;

  const leader = project.relationship === 'leader';
  const member = leader || project.relationship === 'member';
  const invited = project.relationship === 'invited';
  const canJoin = project.open && (!project.relationship || invited);
  const category = categories[project.category];

  function join(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const { note = '' } = formValues(event.currentTarget);
    void action.run(async () => {
      await api(`${path}/join`, { method: 'POST', body: { note } });
      record.refresh();
    });
  }

  return <>
    <Link className="back-link" href={member || invited ? '/mine' : '/'}>← {member || invited ? 'My projects' : 'Discover'}</Link>
    <header className="project-header">
      <div className="row">
        <span className={`category ${project.category}`}><b aria-hidden="true">{category.symbol}</b>{category.title}</span>
        <span className="muted">{project.visibility === 'private' ? 'Private project' : 'Public project'}</span>
      </div>
      <h1>{project.title}</h1>
      <p className="muted">Led by {project.leaderName} · {project.university} · {project.open ? 'Ends' : 'Ended'} {formatDate(project.endsAt)}</p>
      <p className="project-description">{project.description}</p>
      {project.skills.length > 0 && <ul className="tags" aria-label="Skills">{project.skills.map((skill) => <li key={skill}>{skill}</li>)}</ul>}
    </header>
    {!member && <Panel title="Join the team">
      {user === undefined && <p role="status">Checking your account…</p>}
      {user === null && project.open && <Link className="button primary" href="/signin">Sign in to join</Link>}
      {user && !user.emailVerified && canJoin && <Link className="button primary" href="/verify-email">Verify email to join</Link>}
      {user?.emailVerified && canJoin && <form className="fields" onSubmit={join}>
        {invited && <p>You have an invitation from the project lead.</p>}
        {project.joinMode === 'approval' && !invited && <label>Application note <span className="muted">(optional)</span><textarea name="note" rows={3} maxLength={500} placeholder="Tell the lead how you could help." /></label>}
        <Notice>{action.error}</Notice>
        <button className="button primary" disabled={action.busy}>{invited ? 'Accept invitation' : project.joinMode === 'instant' ? 'Join project' : 'Submit application'}</button>
      </form>}
      {project.open && project.relationship === 'pending' && <p role="status">Application awaiting review.</p>}
      {project.relationship === 'declined' && <p role="status">The lead declined your application.</p>}
      {!project.open && <p>This project has ended.</p>}
    </Panel>}
    {member && user && <TeamWorkspace path={path} user={user} leader={leader} open={project.open} />}
    {leader && <Membership path={path} open={project.open} onChange={record.refresh} />}
  </>;
}

function Membership({ path, open, onChange }: { path: string; open: boolean; onChange: () => void }) {
  const applications = useResource<Application[]>(`${path}/applications`);
  const invite = useAction();
  const review = useAction();

  function inviteStudent(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const { email } = formValues(form);
    void invite.run(async () => {
      await api(`${path}/invitations`, { method: 'POST', body: { email } });
      form.reset();
    }, 'If this account is registered and eligible, the invitation will appear under My projects.');
  }

  function decide(studentId: number, decision: 'accepted' | 'declined') {
    void review.run(async () => {
      await api(`${path}/applications/${studentId}`, { method: 'PUT', body: { decision } });
      applications.refresh();
      onChange();
    });
  }

  return <div className="workspace-grid">
    <Panel title="Applications">
      <Notice>{applications.error || review.error}</Notice>
      {applications.data?.length === 0 && <p className="muted">No applications yet.</p>}
      {applications.data?.map((application) => <article className="list-row" key={application.studentId}>
        <div><strong>{application.name}</strong><p className="muted">{application.university} · {application.status}</p>
          {application.skills.length > 0 && <p className="muted">{application.skills.join(', ')}</p>}
          {application.note && <p className="copy">{application.note}</p>}
        </div>
        {open && application.status === 'pending' && <div className="row">
          <button className="button secondary" disabled={review.busy} onClick={() => decide(application.studentId, 'declined')}>Decline</button>
          <button className="button primary" disabled={review.busy} onClick={() => decide(application.studentId, 'accepted')}>Accept</button>
        </div>}
      </article>)}
    </Panel>
    {open && <Panel title="Invite a teammate"><form className="fields" onSubmit={inviteStudent}>
      <label>Account email<input type="email" name="email" required /></label>
      <Notice>{invite.error}</Notice>
      {invite.success && <p className="success" role="status">{invite.success}</p>}
      <button className="button secondary" disabled={invite.busy}>Invite</button>
    </form></Panel>}
  </div>;
}

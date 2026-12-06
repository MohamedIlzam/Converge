'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useEffect, useState, type FormEvent, type ReactNode } from 'react';
import { api, categories, formValues, RequestError, tags, useResource, type Category, type Project, type Student } from './api-client';
import { ProjectScreen } from './project-screen';

import { Notice, Panel, useAction } from './ui';
import { VerifyEmail } from './verify-email';

export function Converge({ section, projectId }: { section: string; projectId?: string }) {
  const router = useRouter();
  const [user, setUser] = useState<Student | null>();
  const [loadError, setLoadError] = useState('');
  const action = useAction();

  useEffect(() => {
    const controller = new AbortController();
    api<Student>('/me', { signal: controller.signal }).then(setUser).catch((error) => {
      if (controller.signal.aborted) return;
      if (!(error instanceof RequestError) || error.status !== 401) setLoadError(error.message);
      setUser(null);
    });
    return () => controller.abort();
  }, []);

  async function signOut() {
    await action.run(async () => {
      await api('/auth/logout', { method: 'POST' });
      setUser(null);
      router.push('/');
    });
  }

  function authenticated(student: Student) {
    setUser(student);
    router.push(student.emailVerified ? '/' : '/verify-email');
  }

  let screen: ReactNode;
  if (section === 'discover') {
    screen = <Discovery user={user} />;
  } else if (section === 'project' && projectId) {
    screen = <ProjectScreen key={`${projectId}:${user?.id ?? 0}`} projectId={projectId} user={user} />;
  } else if (section === 'verify-email') {
    screen = <VerifyEmail user={user} onVerified={setUser} />;
  } else if (section === 'signin' || section === 'register') {
    screen = <Account key={section} registration={section === 'register'} onAuth={authenticated} />;
  } else if (user === undefined) {
    screen = <p role="status">Loading your account…</p>;
  } else if (!user) {
    screen = <Panel title="Sign in to continue"><p className="muted">Use your student account to access this page.</p><Link className="button primary" href="/signin">Sign in</Link></Panel>;
  } else if (!user.emailVerified && (section === 'publish' || section === 'mine')) {
    screen = <Panel title="Verify your email"><p className="muted">Verify your email before creating or joining a team.</p>
      <Link className="button primary" href="/verify-email">Verify email</Link></Panel>;
  } else if (section === 'publish') {
    screen = <Publish />;
  } else if (section === 'profile') {
    screen = <Profile user={user} onSave={setUser} />;
  } else {
    screen = <MyProjects />;
  }

  return (
    <div className="shell">
      <a className="skip" href="#main">Skip to main content</a>
      <aside className="sidebar">
        <Link href="/" className="brand"><span className="brand-mark" aria-hidden="true">✣</span>converge<span className="brand-dot">.</span></Link>
        <nav aria-label="Main navigation">
          <Link className={section === 'discover' ? 'current' : ''} aria-current={section === 'discover' ? 'page' : undefined} href="/"><span aria-hidden="true">◈</span> Discover</Link>
          {user && <>
            <Link className={section === 'mine' ? 'current' : ''} aria-current={section === 'mine' ? 'page' : undefined} href="/mine"><span aria-hidden="true">▥</span> My projects</Link>
            <Link className={section === 'profile' ? 'current' : ''} aria-current={section === 'profile' ? 'page' : undefined} href="/profile"><span aria-hidden="true">◎</span> My profile</Link>
          </>}
        </nav>
        <div className="sidebar-foot">{user && <><strong>{user.name}</strong><span>{user.university}</span></>}</div>
      </aside>
      <main id="main" className="main">
        <div className="topbar">
          <Link href="/" className="mobile-brand"><span aria-hidden="true">✣ </span>converge.</Link>
          <div className="top-actions">
            {user ? <>
              <button className="button text-button" onClick={signOut} disabled={action.busy}>Sign out</button>
              {user.emailVerified
                ? <Link className="button primary" href="/publish"><span aria-hidden="true">+</span> New project</Link>
                : <Link className="button primary" href="/verify-email">Verify email</Link>}
            </> : user === null && <>
              <Link className="button text-button" href="/signin">Sign in</Link>
              <Link className="button primary" href="/register">Create account</Link>
            </>}
          </div>
        </div>
        <Notice>{loadError || action.error}</Notice>
        {screen}
      </main>
    </div>
  );
}

function Discovery({ user }: { user: Student | null | undefined }) {
  const [term, setTerm] = useState('');
  const [search, setSearch] = useState('');
  const [category, setCategory] = useState<Category | ''>('');
  const [before, setBefore] = useState<number[]>([]);
  const params = new URLSearchParams({ q: search, category });
  const cursor = before.at(-1);
  if (cursor) params.set('before', String(cursor));
  const list = useResource<Project[]>(`/projects?${params}`);
  useEffect(() => { list.refresh(); }, [user?.id, list.refresh]);

  return <>
    <section className="hero">
      <div className="hero-art" aria-hidden="true"><i /><i /><i /><b>✦</b></div>
      <div className="hero-content">
        <div className="hero-kicker">FOR STUDENTS ACROSS SRI LANKA</div>
        <h1>Build something<br />beyond campus<span>.</span></h1>
        <p>Find people to build with, from weekend hackathons to ideas worth a semester.</p>
        <Link className="button hero-button" href={user ? (user.emailVerified ? '/publish' : '/verify-email') : '/register'}>{user ? (user.emailVerified ? 'Start a project' : 'Verify email') : 'Join Converge'} <span aria-hidden="true">↗</span></Link>
      </div>
    </section>
    <section className="discover" aria-labelledby="discover-title">
      <div className="section-heading"><div><h2 id="discover-title">Discover projects</h2><p>Explore what students are building across campuses.</p></div></div>
      <form className="search" onSubmit={(event) => { event.preventDefault(); setBefore([]); setSearch(term.trim()); }}>
        <input aria-label="Search projects" placeholder="Search projects or skills" value={term} onChange={(event) => setTerm(event.target.value)} maxLength={100} />
        <button className="button secondary">Search</button>
      </form>
      <div className="filters" aria-label="Filter by category">
        <button className="filter" aria-pressed={!category} onClick={() => { setCategory(''); setBefore([]); }}>All projects</button>
        {(Object.keys(categories) as Category[]).map((key) => (
          <button key={key} className="filter" aria-pressed={category === key} onClick={() => { setCategory(key); setBefore([]); }}>{categories[key].title}</button>
        ))}
      </div>
      <Notice>{list.error}</Notice>
      {list.data ? <>
        <ProjectGrid projects={list.data} empty={search || category ? 'No projects match your filters.' : 'Public projects will appear here when students publish them.'} />
        {(before.length > 0 || list.data.length === 25) && <div className="row pagination">
          <button className="button secondary" disabled={!before.length} onClick={() => setBefore(before.slice(0, -1))}>Previous</button>
          <button className="button secondary" disabled={list.data.length < 25} onClick={() => setBefore([...before, list.data!.at(-1)!.id])}>Next</button>
        </div>}
      </> : !list.error && <p role="status">Loading projects…</p>}
    </section>
  </>;
}

function ProjectGrid({ projects, empty }: { projects: Project[]; empty: string }) {
  if (!projects.length) return <div className="empty"><span aria-hidden="true">✳</span><p>{empty}</p></div>;
  return <div className="project-grid">
    {projects.map((project) => {
      const category = categories[project.category];
      return <article className="project-card" key={project.id}>
        <div className="card-meta"><span className={`category ${project.category}`}><b aria-hidden="true">{category.symbol}</b>{category.title}</span>
          <span className="muted">{project.visibility === 'private' ? 'Private' : project.joinMode === 'instant' ? 'Instant join' : 'Apply to join'}</span>
        </div>
        <h3><Link href={`/projects/${project.id}`}>{project.title}</Link></h3>
        <p className="card-description">{project.description}</p>
        <ul className="tags" aria-label="Skills">{project.skills.map((skill) => <li key={skill}>{skill}</li>)}</ul>
        <div className="card-foot"><span>{project.university}</span><span>{project.relationship || (project.open ? `${project.memberCount} on team` : 'Ended')}</span></div>
      </article>;
    })}
  </div>;
}

function MyProjects() {
  const list = useResource<Project[]>('/projects/mine');
  return <><div className="section-heading"><div><h1>My projects</h1><p>Find your teams, invitations, and applications.</p></div></div>
    <Notice>{list.error}</Notice>
    {list.data ? <ProjectGrid projects={list.data} empty="Your projects and invitations will appear here." /> : !list.error && <p role="status">Loading projects…</p>}
  </>;
}

function Account({ registration, onAuth }: { registration: boolean; onAuth: (user: Student) => void }) {
  const action = useAction();
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const { email, password, name, university } = formValues(event.currentTarget);
    void action.run(async () => {
      const user = await api<Student>(registration ? '/auth/register' : '/auth/login', {
        method: 'POST', body: registration ? { email, password, name, university, skills: [] } : { email, password },
      });
      onAuth(user);
    });
  }
  return <div className="form-page">
    <h1>{registration ? 'Create your account' : 'Welcome back'}</h1>
    <form className="panel fields" onSubmit={submit}>
      {registration && <>
        <label>Full name<input name="name" autoComplete="name" required minLength={2} maxLength={80} /></label>
        <label>University<input name="university" autoComplete="organization" required minLength={2} maxLength={100} /></label>
      </>}
      <label>Email<input name="email" type="email" autoComplete="email" required maxLength={254} /></label>
      <label>Password<input name="password" type="password" autoComplete={registration ? 'new-password' : 'current-password'} required minLength={registration ? 12 : undefined} maxLength={72} /></label>
      {registration && <p className="field-hint">Use at least 12 characters.</p>}
      <Notice>{action.error}</Notice>
      <button className="button primary" disabled={action.busy}>{registration ? 'Create account' : 'Sign in'}</button>
    </form>
    <p className="muted">{registration ? <>Already a member? <Link href="/signin">Sign in</Link></> : <>New to Converge? <Link href="/register">Create an account</Link></>}</p>
  </div>;
}

function Profile({ user, onSave }: { user: Student; onSave: (user: Student) => void }) {
  const action = useAction();
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const { name, university, skills } = formValues(event.currentTarget);
    void action.run(async () => {
      onSave(await api<Student>('/me', { method: 'PUT', body: { name, university, skills: tags(skills) } }));
    }, 'Profile saved.');
  }
  return <div className="form-page">
    <h1>My profile</h1>
    <form className="panel fields" onSubmit={submit}>
      <label>Full name<input name="name" defaultValue={user.name} required minLength={2} maxLength={80} /></label>
      <label>University<input name="university" defaultValue={user.university} required minLength={2} maxLength={100} /></label>
      <label>Skills<input name="skills" defaultValue={user.skills.join(', ')} placeholder="React, research, UI design" /></label>
      <p className="field-hint">Separate up to eight skills with commas.</p>
      <Notice>{action.error}</Notice>
      <p role="status" className="success">{action.success}</p>
      <button className="button primary" disabled={action.busy}>Save profile</button>
    </form>
  </div>;
}

function Publish() {
  const router = useRouter();
  const action = useAction();
  const [category, setCategory] = useState<Category>('passion');
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const { skills, ...values } = formValues(event.currentTarget);
    void action.run(async () => {
      const project = await api<{ id: number }>('/projects', { method: 'POST', body: { ...values, skills: tags(skills) } });
      router.push(`/projects/${project.id}`);
    });
  }
  return <div className="form-page">
    <h1>Start a project</h1>
    <form className="panel fields" onSubmit={submit}>
      <label>Project title<input name="title" minLength={4} maxLength={100} required /></label>
      <label>Description<textarea name="description" rows={5} minLength={20} maxLength={2000} required placeholder="What are you building and what kind of help do you need?" /></label>
      <label>Category<select name="category" value={category} onChange={(event) => setCategory(event.target.value as Category)}>
        {(Object.keys(categories) as Category[]).map((key) => <option value={key} key={key}>{categories[key].title}</option>)}
      </select></label>
      <p className="field-hint">This project stays open for {categories[category].days} days.</p>
      <div className="form-grid">
        <label>Visibility<select name="visibility"><option value="public">Public</option><option value="private">Private · invitation only</option></select></label>
        <label>Join mode<select name="joinMode"><option value="approval">Review applications</option><option value="instant">Instant join</option></select></label>
      </div>
      <label>Skills you need<input name="skills" placeholder="Python, Figma, research" /></label>
      <p className="field-hint">Separate up to eight skills with commas.</p>
      <Notice>{action.error}</Notice>
      <button className="button primary" disabled={action.busy}>Publish project</button>
    </form>
  </div>;
}

'use client';

import { useEffect, useState, type FormEvent } from 'react';
import { api, formValues, formatDate, useResource, type Message, type Milestone, type Student, type Workspace } from './api-client';
import { Notice, Panel, useAction } from './ui';

type WorkspaceProps = { path: string; user: Student; leader: boolean; open: boolean };

export function TeamWorkspace({ path, user, leader, open }: WorkspaceProps) {
  const root = `${path}/workspace`;
  const record = useResource<Workspace>(root);
  const action = useAction();
  const workspace = record.data;

  useEffect(() => {
    const timer = window.setInterval(() => { if (!document.hidden) record.refresh(); }, 12_000);
    return () => window.clearInterval(timer);
  }, [record.refresh]);

  function create(event: FormEvent<HTMLFormElement>, endpoint: string) {
    event.preventDefault();
    const form = event.currentTarget;
    const { assigneeId, milestoneId, ...body } = formValues(form);
    void action.run(async () => {
      await api(`${root}/${endpoint}`, {
        method: 'POST',
        body: endpoint === 'tasks' ? { ...body, assigneeId: assigneeId ? Number(assigneeId) : null, milestoneId: milestoneId ? Number(milestoneId) : null } : body,
      });
      form.reset();
      record.refresh();
    });
  }

  function update(item: Milestone, endpoint: string) {
    void action.run(async () => {
      await api(`${root}/${endpoint}/${item.id}`, { method: 'PUT', body: { done: !item.done } });
      record.refresh();
    });
  }

  function assign(event: FormEvent<HTMLFormElement>, taskId: number) {
    event.preventDefault();
    const { assigneeId } = formValues(event.currentTarget);
    void action.run(async () => {
      await api(`${root}/tasks/${taskId}/assignee`, { method: 'PUT', body: { assigneeId: assigneeId ? Number(assigneeId) : null } });
      record.refresh();
    });
  }

  return <section aria-labelledby="workspace-title">
    <div className="section-heading"><div><h2 id="workspace-title">Team workspace</h2>{!open && <p>This project has ended. The workspace is read-only.</p>}</div></div>
    <Notice>{record.error || action.error}</Notice>
    <div className="workspace-grid">
      <Chat root={root} open={open} />
      <Panel title="Team members">
        {workspace?.members.map((member) => <div className="list-row" key={member.id}>
          <div className="avatar" aria-hidden="true">{member.name[0]?.toUpperCase()}</div>
          <div><strong>{member.name}</strong><p className="muted">{member.university}</p>
            {member.skills.length > 0 && <p className="muted">{member.skills.join(', ')}</p>}
          </div>
        </div>)}
        <div className="list-row"><div className="avatar nexus-avatar" aria-hidden="true">✦</div><div><strong>Nexus</strong><p className="muted">Team check-ins</p></div></div>
      </Panel>
      {workspace && <>
        <Panel title="Tasks">
          {workspace.tasks.length === 0 && <p className="muted">No tasks yet.</p>}
          {workspace.tasks.map((task) => {
            const assignee = workspace.members.find((member) => member.id === task.assigneeId);
            const milestone = workspace.milestones.find((item) => item.id === task.milestoneId);
            const suggestion = workspace.members.find((member) => member.id === task.suggestedAssigneeId);
            return <div key={task.id}>
              <PlanItem item={task} info={[assignee?.name ?? 'Unassigned', milestone?.title, task.requiredSkill].filter(Boolean).join(' · ')}
                disabled={!open || action.busy || !(leader || !task.assigneeId || task.assigneeId === user.id)} update={() => update(task, 'tasks')} />
              {open && leader && !task.done && <details>
                <summary>{suggestion ? `Nexus suggests ${suggestion.name}` : 'Change assignee'}</summary>
                <form className="fields" onSubmit={(event) => assign(event, task.id)}>
                  <label>Assign {task.title}<select name="assigneeId" key={task.assigneeId ?? task.suggestedAssigneeId ?? 0}
                    defaultValue={task.assigneeId ?? task.suggestedAssigneeId ?? ''}>
                    <option value="">Unassigned</option>
                    {workspace.members.map((member) => <option key={member.id} value={member.id}>{member.name}</option>)}
                  </select></label>
                  <button className="button secondary small" disabled={action.busy}>Confirm assignee</button>
                </form>
              </details>}
            </div>;
          })}
          {open && <details><summary>Add a task</summary><form className="fields" onSubmit={(event) => create(event, 'tasks')}>
            <label>Task title<input name="title" minLength={2} maxLength={100} required /></label>
            <label>Assignee<select name="assigneeId"><option value="">Unassigned</option>{workspace.members.map((member) => <option key={member.id} value={member.id}>{member.name}</option>)}</select></label>
            <label>Milestone<select name="milestoneId"><option value="">No milestone</option>{workspace.milestones.map((item) => <option key={item.id} value={item.id}>{item.title}</option>)}</select></label>
            <label>Required skill<input name="requiredSkill" maxLength={32} placeholder="Optional, e.g. Go" /></label>
            <label>Task due date<input type="date" name="dueDate" /></label>
            <button className="button secondary" disabled={action.busy}>Add task</button>
          </form></details>}
        </Panel>
        <Panel title="Milestones">
          {workspace.milestones.length === 0 && <p className="muted">No milestones yet.</p>}
          {workspace.milestones.map((item) => <PlanItem key={item.id} item={item} disabled={!open || !leader || action.busy} update={() => update(item, 'milestones')} />)}
          {open && leader && <details><summary>Add a milestone</summary><form className="fields" onSubmit={(event) => create(event, 'milestones')}>
            <label>Milestone title<input name="title" minLength={2} maxLength={100} required /></label>
            <label>Milestone due date<input type="date" name="dueDate" /></label>
            <button className="button secondary" disabled={action.busy}>Add milestone</button>
          </form></details>}
        </Panel>
        <Panel title="Shared links">
          {workspace.links.length === 0 && <p className="muted">No shared links yet.</p>}
          {workspace.links.map((link) => <p className="copy" key={link.id}><a href={link.url} target="_blank" rel="noopener noreferrer">{link.title} ↗</a></p>)}
          {open && <details><summary>Share a link</summary><form className="fields" onSubmit={(event) => create(event, 'links')}>
            <label>Link title<input name="title" minLength={2} maxLength={100} required /></label>
            <label>URL<input type="url" name="url" maxLength={2000} required /></label>
            <button className="button secondary" disabled={action.busy}>Add link</button>
          </form></details>}
        </Panel>
      </>}
    </div>
  </section>;
}

function PlanItem({ item, info, disabled, update }: { item: Milestone; info?: string; disabled: boolean; update: () => void }) {
  return <label className={`plan-item ${item.done ? 'done' : ''}`}>
    <input type="checkbox" checked={item.done} onChange={update} disabled={disabled} />
    <span><strong>{item.title}</strong>{(info || item.dueDate) && <span className="muted">{[info, item.dueDate ? `Due ${formatDate(item.dueDate)}` : ''].filter(Boolean).join(' · ')}</span>}</span>
  </label>;
}

function Chat({ root, open }: { root: string; open: boolean }) {
  const latest = useResource<Message[]>(`${root}/messages`);
  const [older, setOlder] = useState<Message[]>([]);
  const [historyEnd, setHistoryEnd] = useState(false);
  const [draft, setDraft] = useState('');
  const posting = useAction();
  const history = useAction();

  useEffect(() => {
    const timer = window.setInterval(() => { if (!document.hidden) latest.refresh(); }, 4_000);
    return () => window.clearInterval(timer);
  }, [latest.refresh]);

  const byId = new Map([...older, ...(latest.data ?? [])].map((message) => [message.id, message]));
  const messages = [...byId.values()].sort((a, b) => a.id - b.id);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void posting.run(async () => {
      await api(`${root}/messages`, { method: 'POST', body: { body: draft } });
      setDraft('');
      latest.refresh();
    });
  }

  function loadHistory() {
    const first = messages[0];
    if (!first) return;
    void history.run(async () => {
      const earlier = await api<Message[]>(`${root}/messages?before=${first.id}`);
      setHistoryEnd(earlier.length < 50);
      setOlder([...earlier, ...older]);
    });
  }

  return <Panel title="Team chat">
    <Notice>{latest.error || posting.error || history.error}</Notice>
    {latest.data?.length === 50 && !historyEnd && <button className="button secondary small" disabled={history.busy} onClick={loadHistory}>Load earlier messages</button>}
    {latest.data?.length === 0 && <p className="muted">Start the conversation or mention @Nexus for a task check-in.</p>}
    <ol className="messages" aria-label="Team chat messages">
      {[...messages].reverse().map((message) => <li key={message.id} className={message.nexus ? 'nexus-message' : ''}>
        <div className="row"><strong>{message.nexus && '✦ '}{message.author}</strong><time dateTime={message.createdAt} title={formatDate(message.createdAt)}>{new Intl.DateTimeFormat('en-LK', { hour: '2-digit', minute: '2-digit', timeZone: 'Asia/Colombo' }).format(new Date(message.createdAt))}</time></div>
        <p className="copy">{message.body}</p>
      </li>)}
    </ol>
    {open && <form className="fields chat-form" onSubmit={submit}>
      <label>Message<textarea name="body" rows={2} maxLength={2000} value={draft} onChange={(event) => setDraft(event.target.value)} required /></label>
      <button className="button primary" disabled={posting.busy || !draft.trim()}>Send message</button>
    </form>}
  </Panel>;
}

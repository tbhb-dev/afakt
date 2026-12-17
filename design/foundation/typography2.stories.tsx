import React from 'react'
import { historyRun as run } from '../_lib/fixtures'
import { Button } from '../components/button'
import { Dialog } from '../components/dialog'
import { StatusChip } from '../components/status-chip'
import { IssueList } from '../experiences/planning/screens/issue-list'
import './typography.css'

export default { title: 'Foundation/Typography/2 In context' }

export const TypographyInContext = () => (
  <main className="spec type-sheet">
    <h1>Typography in context</h1>
    <section id="planning">
      <h2>Planning</h2>
      <IssueList />
    </section>

    <section>
      <small>Agent session / {run.name}</small>
      <h2>{run.issue.title}</h2>
      <div className="type-session">
        <div>
          <h3>{run.issue.assignee} <small>14:26 UTC</small></h3>
          <p>After I reconnect, the last reply appears twice. Can you check
            what happens when <code>resume()</code> reads the saved cursor?</p>
          <h3>Agent <small>14:29 UTC</small></h3>
          <p>The feed includes the turn at the cursor. We already have that
            turn in local history. I changed the query to start at
            <code> cursor + 1</code> and added a reconnect test.</p>
          <h3>{run.issue.assignee} <small>{run.issue.updated} UTC</small></h3>
          <p>Please check the empty session case before review.</p>
        </div>
        <aside>
          <h3>Linked records</h3>
          <p><a href="#planning"><code>{run.issue.id}</code> · {run.issue.title}</a></p>
          <p><a href="#patch">Commit <code>{run.sha.slice(0, 8)}</code></a></p>
          <StatusChip state="Decision">{run.issue.readiness}</StatusChip>
        </aside>
      </div>
    </section>

    <section id="patch">
      <h2>Run output</h2>
      <div className="type-counts">
        <StatusChip state="Routine">Live</StatusChip>
        {Object.entries(run.checks).map(([label, count]) => (
          <span key={label}><span className="muted">{label}</span> <code className="tbhbdev-text-data-small" data-zero={count === 0}>{count}</code></span>
        ))}
        <small>14:32:08 UTC</small>
      </div>
      <pre>{`14:32:06  INFO  Loaded checkpoint at turn 108
14:32:07  INFO  Received turns 109–111
14:32:08  PASS  resume › appends each reply once`}</pre>
      <pre>{`diff --git a/session.ts b/session.ts
@@ -42,1 +42,1 @@
`}<span className="type-old">- return feed.readFrom(cursor)</span>{'\n'}
        <span>+ return feed.readFrom(cursor + 1)</span></pre>
    </section>

    <section>
      <article>
        <small>Operator guide / Sessions</small>
        <h2>Recover a conversation after a disconnect</h2>
        <p>Closing the browser leaves the agent running. When you reopen the
          session, the client reads the last saved turn from local history
          before asking the feed for new replies. The saved turn number is
          the <code>cursor</code>.</p>
        <h3>Check the handoff</h3>
        <ol>
          <li>Open the run from the issue and find the last complete reply.</li>
          <li>Compare its turn number with the checkpoint in the run log.</li>
          <li>Resume the session and check the first incoming turn.</li>
        </ol>
        <p>Turn numbers start at one. An empty history uses zero as its
          checkpoint, so the same rule works for a new session.</p>
        <table>
          <thead><tr><th>History</th><th>Cursor</th><th>First turn requested</th></tr></thead>
          <tbody>
            <tr><td>Empty</td><td>0</td><td>1</td></tr>
            <tr><td>Restored</td><td>108</td><td>109</td></tr>
          </tbody>
        </table>
        <h3>Report a gap</h3>
        <p>If a reply is missing, keep the original session open. Copy the run
          name and the timestamp of the last complete turn into the issue so
          the reviewer can match the gap to a feed request.</p>
      </article>
    </section>

    <section>
      <h2>Review request</h2>
      <Dialog
        trigger={<Button primary>Prepare review</Button>}
        title="Prepare review"
        description={run.issue.id + ' · ' + run.issue.title}
      >
        <form className="type-fields">
          <label>Reviewer<span className="reticle"><input required defaultValue={run.issue.assignee} /></span></label>
          <label>Run name<span className="reticle"><input required className="mono" defaultValue={run.name} /></span></label>
          <label>Review notes <span className="muted">Optional</span><span className="reticle"><textarea rows={3} defaultValue="Check that reconnecting restores each reply once." /></span></label>
        </form>
      </Dialog>
    </section>
  </main>
)

TypographyInContext.storyName = 'Typography in context'

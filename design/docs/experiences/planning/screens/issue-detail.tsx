import { RecordText } from '@afakt/ui'
import { SbC49EmptyAndErrorStatesNewScreensNextRetry as nextRetry } from '@afakt/fixtures'
import { useLocked } from '@afakt/fixtures'
import React, { useState } from 'react'
import { Time } from '@afakt/ui'
import { TimesSample as sample } from '@afakt/fixtures'
import { Button } from '@afakt/ui'
import { StatusChip } from '@afakt/ui'
import { DetailChecks as checks, DetailHead as defaultHead, DetailTitle as title, DetailLongTitle as longTitle, type DetailScenario as Scenario } from '@afakt/fixtures'
import { Select } from '@afakt/ui'
import { SbC46NativeIssueStatusFields as fields, SbC46NativeIssueStatusIssues as issues, SbC46NativeIssueStatusReconnectBlockers as reconnectBlockers, SbC46NativeIssueStatusStatuses as statuses } from '@afakt/fixtures'
import './issue-detail.css'

export function IssueDetail({
  scenario, snapshot, failed = false, refused = false, duplicate = false, readiness = scenario === 'early' ? 'Needs review' : 'Ready',
}: { scenario: Scenario; snapshot?: {
  status: string; blockedBy: string[]; events: string[][]; head: string
}; failed?: boolean; refused?: boolean; duplicate?: boolean; readiness?: string }) {
  const head = snapshot?.head ?? defaultHead
  const locked = useLocked() || !!snapshot
  const early = scenario === 'early'
  const busy = scenario === 'busy'
  const verification = early && readiness !== 'Ready' ? 'Unverified' : 'Verified'
  const blockedBy = snapshot?.blockedBy ?? (busy ? reconnectBlockers : [])
  const initial = early ? 'Backlog' : 'In review'
  const [status, setStatus] = useState(snapshot?.status ?? initial)
  const [target, setTarget] = useState(duplicate ? 'Duplicate' : early ? 'Todo' : 'Done')
  const [original, setOriginal] = useState('')
  const [attempted, setAttempted] = useState(refused)
  const [moves, setMoves] = useState<string[]>([])
  const done = status === 'Done'
  const gate = statuses.indexOf(target) > statuses.indexOf('Backlog') &&
    (readiness !== 'Ready' ? 'Readiness must be Ready.' :
      verification !== 'Verified' ? 'Verification must be Verified for a Defect.' : '')
  const reason = gate || (target === 'Duplicate' && !original && 'Choose the issue this duplicates.')
  function move() {
    setAttempted(true)
    if (reason) return
    setStatus(target)
    setMoves([target === 'Duplicate' ? 'Marked SG-192 as a duplicate of ' + original + '.' : 'Moved SG-192 to ' + target + '.', ...moves])
    setAttempted(false)
  }
  const review = busy ? 'Requested changes after reconnect tests failed.' : 'Approved PR #418 at ' + head + '.'
  const events = snapshot?.events ?? [
    ...moves.map(action => [sample.moved, 'Operator · Ada Chen', action]),
    ...(early ? [] : [
      [sample.reviewed, 'Agent · Review 31', review],
      [sample.published, 'Agent · Run 812', 'Pushed ' + head + ' and requested review.'],
      [sample.started, 'Operator · Ada Chen', 'Moved SG-192 to In progress and started run 812.'],
    ]),
    [sample.created, 'Operator · Ada Chen', 'Created SG-192 under SG-160.'],
  ]
  return (
    <article className="record">
      <div className="row context">
        <code>Planning / Sky Route / Issues / SG-192</code>
        <span className="push">Updated <Time iso={events[0][0]} /></span>
      </div>
      <h1>{busy ? longTitle : title}</h1>
      <div className="issue-facets">
        <strong>Defect</strong>
        <span>Status <StatusChip state={done || status === 'Duplicate' || status === 'Not planned' ? 'Ended' : 'Routine'}>{status}</StatusChip></span>
        <span>Readiness <strong>{readiness}</strong></span>
        <span>Verification <strong>{verification}</strong></span>
        <span>Blocked by <strong><RecordText>{blockedBy.join(', ') || 'None'}</RecordText></strong></span>
      </div>
      <section className="issue-transition">
        <h2>GitHub issue status</h2>
        <p>Moving past Backlog requires Readiness to be Ready. Defects also require Verification to be Verified.</p>
        {!locked && <div className="issue-facets">
          <Select label="New status" options={statuses} value={target} onValueChange={value => { setTarget(value); setAttempted(false) }} />
          {target === 'Duplicate' && <div className="issue-facets">
            Duplicate of
            <Select label="Duplicate of" placeholder="Choose issue" options={issues.filter(i => i.id !== 'SG-192' && !i.duplicateOf).map(i => i.id)}
              value={original} onValueChange={value => { setOriginal(value); setAttempted(false) }} />
            {issues.find(i => i.id === original)?.title}
          </div>}
          <Button primary disabled={target === status} onClick={move}>Move to {target}</Button>
        </div>}
        {failed && !moves.length && target === 'Done' && <p role="alert" className="warning">
          GitHub couldn’t move <RecordText>SG-192</RecordText> to Done. The issue remains In review. Choose Move to Done to retry.
          {' '}Next status refresh <Time iso={nextRetry} date />. Only you can retry the change.
        </p>}
        {attempted && reason && <p role="alert" className="warning">Cannot move to {target}. {reason}</p>}
        <p className="context">The Work project syncs its Status from GitHub.</p>
      </section>
      <div className="columns">
        <div>
          <section>
            <h2>Acceptance criteria</h2>
            <div className="entry"><StatusChip state={early || busy ? 'Unknown' : 'Ended'}>{early ? 'Untested' : busy ? 'Unmet' : 'Met'}</StatusChip>Return to the last open board after reconnecting.</div>
            <div className="entry"><StatusChip state={early ? 'Unknown' : 'Ended'}>{early ? 'Untested' : 'Met'}</StatusChip>Open the default board if access has changed.</div>
            {busy && <div className="entry"><StatusChip state="Unknown">Untested</StatusChip>Keep the active filters and scroll position.</div>}
          </section>
          <section>
            <h2>Pull request checks</h2>
            {early ? 'No checks yet. Run the board tests after the first change.' : <>
              <div className="entry"><span className="muted">Checks passed</span><strong className="issue-check-count">{busy ? '9 of 10' : '3 of 3'}</strong><code>PR <RecordText>#418</RecordText> · {head}</code></div>
              {busy && <div className="warning"><RecordText>Reconnect tests failed. Expected board 17, received board 1.</RecordText></div>}
              <details><summary>View checks</summary>{checks.slice(0, busy ? 10 : 3).map(([name, , , result]) =>
                <div key={name} className="entry">{name}<span className="push"><RecordText>{result}</RecordText></span></div>)}</details>
            </>}
          </section>
          <section>
            <h2>Activity</h2>
            {events.map(([at, actor, action], index) => <div className="entry" key={index}>
              <Time iso={at} /><div><strong><RecordText>{actor}</RecordText></strong><div className="context"><RecordText>{action}</RecordText></div></div>
            </div>)}
          </section>
        </div>
        <aside>
          <section>
            <h2>Organization fields</h2>
            {Object.entries(fields).map(([name, value]) =>
              <div className="entry" key={name}>{name}<strong className="push">{value}</strong></div>)}
            {busy && <h2>Blocked by</h2>}
            {blockedBy.map(id => <div key={id} className="entry"><code>{id}</code>{issues.find(i => i.id === id)?.title}</div>)}
          </section>
          <section>
            <h2>Parent</h2>
            <p><code>SG-160</code> · Keep workspace context</p>
            <h2>Children</h2>
            {early ? 'No child issues yet.' : <>
              <div className="entry"><code>SG-193</code> Save board selection <span className="push">Done</span></div>
              <div className="entry"><code>SG-194</code> Test reconnect <span className="push">{busy ? 'In progress' : 'Done'}</span></div>
            </>}
          </section>
          <section>
            <h2>Linked PRs and runs</h2>
            {snapshot && done ? <p>PR <RecordText>#418</RecordText> · Merged at <RecordText>{head}</RecordText></p>
              : status === 'In progress' ? <RecordText>Run 812 · Build in progress</RecordText>
              : early ? 'No linked PRs or runs yet.' : <>
              <p><a href={'?viewMode=story&id=experiences-factory-screens-pr-detail--' + scenario}>PR <RecordText>#418</RecordText> · {busy ? 'Changes requested' : 'Approved'}</a></p>
              <details><summary><RecordText>Run 812 · Implementation</RecordText></summary>Published <RecordText>{head}</RecordText> at <Time iso={sample.published} />.</details>
              <details><summary><RecordText>Run 31 · Review</RecordText></summary><RecordText>{review}</RecordText></details>
            </>}
          </section>
        </aside>
      </div>
    </article>
  )
}

import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { useState } from 'react'
import { Screen, Work, Count } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { SbC09PatternsRun as run, SbC09PatternsRequests as requests } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/Inbox and triage',
  parameters: { layout: 'fullscreen' },
}

function Inbox({
  index = 0,
  outcome = '',
  revisionChanged = false,
  expanded = false,
  permitted = true,
  wider = false,
  focus = false,
}) {
  const [i, pick] = useState(index),
    [receipts, save] = useState<Record<number, string>>(
      outcome ? { [index]: outcome } : {},
    ),
    [revisions, change] = useState<Record<number, number>>(
      revisionChanged ? { [index]: 8 } : {},
    ),
    [reviewed, review] = useState(expanded),
    [authorized, grant] = useState(permitted),
    [widen, confirm] = useState(wider)
  const [title, owner, left, effect, verify, rollback, test] = requests[i]
  const revision = revisions[i] ?? 7
  const receipt = receipts[i],
    hold = receipt?.endsWith('on hold')
  function decide(value: string) {
    save({ ...receipts, [i]: value })
    confirm(false)
  }
  function move(index: number) {
    pick(index)
    review(false)
    confirm(false)
  }
  const allowed = owner !== 'Ada' && authorized && reviewed
  return (
    <Screen counts={{ 'Active alarms': 0 }} title="Inbox · Release decisions">
      <div className="row">
        <Button disabled={!i} onClick={() => move(i - 1)}>
          Previous request
        </Button>
        <Button
          autoFocus={focus}
          disabled={i === requests.length - 1}
          onClick={() => move(i + 1)}
        >
          Next request
        </Button>
        <div role="status" className="row">
          <Count
            label="Pending"
            n={requests.length - Object.keys(receipts).length}
          />
          <RecordText>{receipt}</RecordText>
        </div>
      </div>
      <section className="cell">
        <h2>{title}</h2>
        <p>
          <RecordText>Staging · {owner} · {left} left · Revision {revision}</RecordText>
        </p>
        <p>
          Release policy requires a second operator for changes to staging.
          Declining leaves staging unchanged.
        </p>
        <Work
          panel
          record={{
            ...run,
            kind: 'Request',
            id: 'release-' + i,
            title,
            revision,
            state: receipt || 'Pending',
            values: { Owner: owner, Scope: 'Staging' },
            relation: effect,
          }}
        />
        {revision > 7 && !reviewed && !receipt && (
          <p role="status">
            <RecordText>Request changed. Review revision {revision} before deciding.</RecordText>
          </p>
        )}
        <details
          open={expanded && revision === 7}
          key={i + '-' + revision}
          onToggle={(e) => review(e.currentTarget.open)}
        >
          <summary><RecordText>Review evidence · Revision {revision}</RecordText></summary>
          <p>
            <RecordText>{effect} · Candidate {revision}</RecordText>
          </p>
          <p><RecordText>Dry run · {test}</RecordText></p>
          <p><RecordText>Verify · {verify}</RecordText></p>
          <p>Rollback · {rollback}</p>
        </details>
        {!receipt ? (
          <>
            {!allowed && (
              <p>
                {owner === 'Ada'
                  ? 'You own this request. Another operator must decide.'
                  : !authorized
                    ? 'Release role required.'
                    : 'Open the current evidence before deciding.'}
              </p>
            )}
            <Button
              disabled={!allowed}
              primary
              onClick={() => decide('Approved once · on hold')}
            >
              Approve once
            </Button>
            <Button disabled={!allowed} onClick={() => confirm(true)}>
              Widen
            </Button>
            {widen && (
              <>
                <p>
                  Allow all signed candidates for this staging task until{' '}
                  <Time iso={sample.due} />.
                </p>
                <Button
                  disabled={!allowed}
                  onClick={() => decide('Wider grant · on hold')}
                >
                  Confirm wider grant
                </Button>
                <Button onClick={() => confirm(false)}>Cancel</Button>
              </>
            )}
            <Button
              disabled={!allowed}
              onClick={() => decide('Declined · No change')}
            >
              Decline
            </Button>
            <div className="row">
              <Button onClick={() => grant(!authorized)}>
                {authorized ? 'Lose release role' : 'Restore release role'}
              </Button>
              <Button
                onClick={() => {
                  change({ ...revisions, [i]: revision + 1 })
                  review(false)
                  confirm(false)
                }}
              >
                Receive new revision
              </Button>
              <Button onClick={() => decide('Kai approved once · Verified')}>
                Receive Kai’s decision
              </Button>
            </div>
          </>
        ) : (
          <>
            <p>
              <RecordText>Receipt · {receipt} ·</RecordText> <Time iso={sample.snapshot} />
            </p>
            {hold && (
              <>
                <p>
                  Hold ends <Time iso={sample.secondDue} />
                </p>
                <Button onClick={() => decide('Undone · No change')}>
                  Undo
                </Button>
                <Button onClick={() => decide('Executing')}>
                  Advance past hold
                </Button>
              </>
            )}
            {receipt === 'Executing' && (
              <Button onClick={() => decide('Executed · Verification pending')}>
                Complete execution
              </Button>
            )}
            {receipt.includes('pending') && (
              <Button onClick={() => decide('Verified')}>{verify}</Button>
            )}
          </>
        )}
      </section>
      <h2>Recent decisions</h2>
      {Object.entries(receipts).map(([id, r]) => (
        <p key={id}>
          {requests[+id][0]} · {r}
        </p>
      ))}
      <p>
        Refresh beacon cache · Kai declined · <Time iso={sample.lastGood} />
      </p>
    </Screen>
  )
}

export const DecisionQueue = () => <Inbox />
export const EvidenceOpen = () => <Inbox expanded />
export const NextRequestFocus = () => <Inbox focus />
export const SelfApprovalBlocked = () => <Inbox index={2} expanded />
export const AuthorityLost = () => <Inbox expanded permitted={false} />
export const RevisionChanged = () => <Inbox revisionChanged />
export const WiderGrantReview = () => <Inbox expanded wider />
export const ApprovedHold = () => <Inbox outcome="Approved once · on hold" />
export const WiderHold = () => <Inbox outcome="Wider grant · on hold" />
export const Reversed = () => <Inbox outcome="Undone · No change" />
export const Declined = () => <Inbox outcome="Declined · No change" />
export const Executing = () => <Inbox outcome="Executing" />
export const VerificationPending = () => (
  <Inbox outcome="Executed · Verification pending" />
)
export const Verified = () => <Inbox outcome="Verified" />
export const DecidedElsewhere = () => (
  <Inbox outcome="Kai approved once · Verified" />
)

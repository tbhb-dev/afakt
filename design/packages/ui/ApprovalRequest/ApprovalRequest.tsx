import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import '../Designed/Designed.css'
export function ApprovalRequest({
  blocked = false,
  reject = false,
  receipt,
  scope,
}: {
  /** Turns off the decisions, because the reader lacks the permission. */
  blocked?: boolean
  /** Ends a submitted decision in `Rejected` in place of `Accepted`. */
  reject?: boolean
  /** The stage of a decision already made, where the request stays. */
  receipt?: 'Submitting' | 'Rejected' | 'Accepted' | 'Executing' | 'Verified' | 'Undone' | 'Expired'
  /** What the request covers, to show before the reason. */
  scope?: string
}) {
  const [state, set] = React.useState<string>(receipt ?? (blocked ? 'Unavailable' : 'Eligible'))
  const [action, choose] = React.useState(receipt ? 'Approve once' : '')
  const id = React.useId()
  React.useEffect(() => {
    if (receipt && state === receipt) return
    const next: Record<string, string> = {
      Submitting: reject ? 'Rejected' : 'Accepted',
      Accepted: 'Executing',
      Executing: 'Verified',
      Verified: 'Expired',
    }
    if (!next[state]) return
    const timer = setTimeout(
      () => set(next[state]),
      state === 'Verified' ? 30000 : 1000,
    )
    return () => clearTimeout(timer)
  }, [state, reject, receipt])
  const available = state === 'Eligible' || state === 'Rejected'
  return (
    <article>
      <h3>Ada Chen requests one retry</h3>
      <div className="pair">
        <div>
          <RecordText>SG-179</RecordText> <RecordText>· r42 ·</RecordText> {scope && <>{scope} · </>}Release feed timed out twice. One retry consumes one
          build slot. Widen permits three attempts for this revision. Decline
          keeps the hold.
        </div>
        <div className="row actions">
          {['Approve once', 'Widen', 'Decline'].map((a) => (
            <span className="reticle" key={a}>
              <button
                aria-describedby={id}
                aria-disabled={!available}
                onClick={() => {
                  if (available) {
                    choose(a)
                    set('Submitting')
                  }
                }}
              >
                {a}
              </button>
            </span>
          ))}
        </div>
      </div>
      <p role="status" id={id}>
        <RecordText>{action} {state}
        {blocked
          ? ' · Missing retry permission'
          : state === 'Rejected'
            ? ' · Revision changed. Review the new evidence.'
            : state === 'Verified'
              ? ' · Undo expires in 30 seconds'
              : state === 'Expired'
                ? ' · Undo window closed'
                : ''}</RecordText>
      </p>
      {['Verified', 'Undone', 'Expired'].includes(state) && (
        <span className="reticle">
          <button
            aria-disabled={state !== 'Verified'}
            onClick={() => state === 'Verified' && set('Undone')}
          >
            Undo decision
          </button>
        </span>
      )}
    </article>
  )
}

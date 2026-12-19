import { RecordText } from '../RecordText/RecordText'
import { SbC31PatternStatesALongReason as longReason } from '@afakt/fixtures'
import React from 'react'
import { useState, useRef } from 'react'
import { Screen } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { StateChip } from '../StateChip/StateChip'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
export default { tags: ['draft'], title: 'Patterns/Forms', parameters: { layout: 'fullscreen' } }

function Proposal({
  phase = 'Draft',
  minutes = '20',
  reason = '',
  invalid = false,
  focus = false,
}) {
  const [value, edit] = useState(minutes),
    [note, write] = useState(reason),
    [state, set] = useState(phase),
    [checked, check] = useState(invalid),
    [rev, advance] = useState(phase === 'Conflict' ? 8 : 7)
  const summary = useRef<HTMLDivElement>(null)
  React.useEffect(() => {
    if (invalid) summary.current?.focus()
  }, [invalid])
  const bad = !Number.isInteger(+value) || +value < 5 || +value > 60
  const busy = state === 'Submitting',
    saved = state === 'Saved'
  function reset() {
    edit(rev === 7 ? '20' : '25')
    write('')
    check(false)
    set('Draft')
  }
  return (
    <Screen counts={{ 'Active alarms': 0 }} title="Review queue · Wait limit">
      <form
        className="cell"
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          check(true)
          if (bad) {
            requestAnimationFrame(() => summary.current?.focus())
            return
          }
          set('Submitting')
          setTimeout(() => {
            if (rev === 7) {
              advance(8)
              set('Conflict')
            } else set('Saved')
          }, 800)
        }}
      >
        <div className="row">
          <StateChip
            state={state === 'Conflict' ? 'Watch' : saved ? 'Ended' : 'Routine'}
          >
            {state}
          </StateChip>
          <RecordText>Observed wait · 18 min ·</RecordText> <Time iso={sample.snapshot} />
        </div>
        {checked && bad && (
          <div role="alert" tabIndex={-1} ref={summary}>
            <a href="#minutes">
              <RecordText>Wait limit needs a whole number from 5 to 60. Edit minutes.</RecordText>
            </a>
          </div>
        )}
        <fieldset disabled={busy || saved} className="stack">
          <legend>Session proposal</legend>
          <label htmlFor="minutes">Wait limit in minutes</label>
          <p id="bounds"><RecordText>Enter 5–60 whole minutes. The team default is 20.</RecordText></p>
          <span className="reticle">
            <input
              autoFocus={focus}
              id="minutes"
              type="number"
              inputMode="numeric"
              required
              min={5}
              max={60}
              aria-describedby={checked && bad ? 'bounds fix' : 'bounds'}
              aria-invalid={checked && bad}
              value={value}
              onBlur={() => check(true)}
              onChange={(e) => edit(e.target.value)}
            />
          </span>
          {checked && bad && <p id="fix"><RecordText>Enter a whole number from 5 to 60.</RecordText></p>}
          <label>
            Reason <span className="muted">Optional</span>
            <span className="reticle">
              <textarea value={note} onChange={(e) => write(e.target.value)} />
            </span>
          </label>
        </fieldset>
        <div role="status">
          {state === 'Conflict' ? (
            <>
              <RecordText>Iris saved revision 8 · 25 min. Your draft · {value} min. Review
              both before replacing the limit.</RecordText>
            </>
          ) : saved ? (
            <>
              <RecordText>Receipt · Revision 9 saved at</RecordText> <Time iso={sample.secondDue} /> <RecordText>·{' '}
              {value} min</RecordText>
            </>
          ) : busy ? (
            'Saving proposal…'
          ) : (
            'No changes applied'
          )}
        </div>
        {!saved && (
          <div className="row">
            <Button primary disabled={busy}>
              {state === 'Conflict' ? 'Replace revision 8' : 'Save'}
            </Button>
            <Button type="button" disabled={busy} onClick={reset}>
              Cancel
            </Button>
          </div>
        )}
      </form>
    </Screen>
  )
}

export const WaitLimit = () => <Proposal />
export const EditedDraft = () => <Proposal minutes="35" reason={longReason} />
export const FieldFocus = () => <Proposal focus />
export const InvalidRange = () => (
  <Proposal invalid minutes="75" reason={longReason} />
)
export const RequiredValue = () => <Proposal invalid minutes="" />
export const FractionalMinutes = () => <Proposal invalid minutes="12.5" />
export const Submitting = () => <Proposal phase="Submitting" minutes="35" />
export const RevisionConflict = () => (
  <Proposal phase="Conflict" minutes="35" reason={longReason} />
)
export const SavedReceipt = () => <Proposal phase="Saved" minutes="35" />

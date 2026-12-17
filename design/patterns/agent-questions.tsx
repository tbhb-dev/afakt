import React from 'react'
import { useState } from 'react'
import { Screen, Work } from './interaction-patterns'
import { Button } from '../components/button'
import { Composer } from './conversation'
export function Question({
  Frame = Screen,
  locked = false,
  many = false,
  changed = false,
}) {
  const draftKey =
    'intent.replay.route.' + (changed ? 'source' : many ? 'routes' : 'single')
  const [saved] = useState(() =>
    JSON.parse(sessionStorage.getItem(draftKey) || '{}'),
  )
  const [choice, set] = useState<number[]>(saved.choice ?? [0]),
    [draft, edit] = useState<string>(saved.draft ?? ''),
    [answer, record] = useState(''),
    [message, post] = useState('')
  const options = changed
    ? [
        'Capture a fresh trace — delays replay',
        'Use archived evidence — excludes today’s traffic',
        'Something else',
      ]
    : [
        'Winter route — reproduces the failure',
        'Spring route — checks the fallback',
        'Something else',
      ]
  return (
    <Frame title="Replay audit">
      <div className="pairing">
        <div className="stack">
          {changed && (
            <p>Superseded · Winter route expired. Choose a new trace source.</p>
          )}
          <p role="status">
            {answer.startsWith('Answered')
              ? 'Trace comparison resumed.'
              : answer.startsWith('Operator')
                ? 'Comparison skipped. Logs continue.'
                : 'Trace comparison waits for input. Log collection continues.'}
          </p>
          <fieldset disabled={locked || !!answer}>
            <legend>
              {changed
                ? 'Which evidence should I use?'
                : many
                  ? 'Which routes should I compare?'
                  : 'Which route should I replay?'}
            </legend>
            <div className="stack">
              {options.map((o, i) => (
                <label key={o}>
                  <span className="reticle">
                    <input
                      type={many ? 'checkbox' : 'radio'}
                      name="route"
                      checked={choice.includes(i)}
                      onChange={(e) =>
                        set(
                          many
                            ? e.target.checked
                              ? [...choice, i]
                              : choice.filter((x) => x !== i)
                            : [i],
                        )
                      }
                    />
                  </span>{' '}
                  {o} {i === 0 && <strong>· Recommended</strong>}
                </label>
              ))}
              <label>
                Other instructions
                <span className="reticle">
                  <input
                    value={draft}
                    onChange={(e) => edit(e.target.value)}
                    onFocus={(e) =>
                      e.target.scrollIntoView({ block: 'center' })
                    }
                  />
                </span>
              </label>
              <Button
                disabled={!draft.trim()}
                onClick={() => {
                  sessionStorage.setItem(
                    draftKey,
                    JSON.stringify({ choice, draft }),
                  )
                  post('Draft saved on this device. The question remains open.')
                }}
              >
                Save draft
              </Button>
              <Button
                primary
                disabled={
                  !choice.length || (choice.includes(2) && !draft.trim())
                }
                onClick={() => {
                  sessionStorage.removeItem(draftKey)
                  post('')
                  record('Sending')
                  setTimeout(
                    () =>
                      record(
                        'Answered · Operator — ' +
                          choice
                            .map((i) => (i === 2 ? draft : options[i]))
                            .join(', '),
                      ),
                    900,
                  )
                }}
              >
                Submit
              </Button>
              {many && (
                <Button
                  onClick={() => {
                    sessionStorage.removeItem(draftKey)
                    record('Operator skipped comparison · Logs only')
                  }}
                >
                  Skip · Collect logs only
                </Button>
              )}
            </div>
          </fieldset>
          <div role="status">
            {answer || 'Pending'}
            {answer.startsWith('Answered') && (
              <p>
                Agent · I’ll resume the comparison with your selection —{' '}
                {answer.split(' — ').slice(1).join(' — ')}
              </p>
            )}
          </div>
        </div>
        <Work />
      </div>
      {message && <p>{message}</p>}
      {!locked && <Composer send={(text) => post('Operator · ' + text)} />}
    </Frame>
  )
}

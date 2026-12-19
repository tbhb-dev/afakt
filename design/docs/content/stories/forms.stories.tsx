import React from 'react'
import { Pair } from './pair'
import { Label } from '@afakt/ui'

function Timeout({ good }: { good: boolean }) {
  const id = React.useId()
  return (
    <>
      {good && <Label htmlFor={id}>Timeout <span className="muted">Optional</span></Label>}
      {good && <span id={id + '-help'}>Enter whole seconds.</span>}
      <input id={id} className="rx-input" placeholder="Timeout" defaultValue="2.5" aria-invalid
        aria-describedby={good ? id + '-help ' + id + '-error' : undefined} />
      <span className="rx-error" id={id + '-error'}>
        {good ? 'Enter a whole number of seconds for the timeout.' : 'Error'}
      </span>
    </>
  )
}

export const TimeoutField = () => (
  <Pair rule="Keep the label, units and correction visible during entry"
    good={<Timeout good />} bad={<Timeout good={false} />} />
)

export default {
  tags: ['draft'],
  title: 'Content/Forms',
  parameters: { layout: 'fullscreen' },
}

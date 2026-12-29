import { RecordText } from '@afakt/ui'
import React, { useState } from 'react'
// By its own path, so //design:boundaries_test reads such an import.
import { Button } from '@afakt/ui/Button'
import { Sheet, Stamp } from './InteractionPatterns'
export function Review({
  action,
  close,
  finish,
  failure = '',
}: {
  action: string
  close: () => void
  finish: () => void
  failure?: string
}) {
  const [state, set] = useState('')
  const busy = state === 'Submitting'
  return (
    <Sheet title={action + '?'} close={close} busy={busy} cancel="Cancel">
      <p>
        {action.startsWith('Delete')
          ? 'Permanently erase the draft. This cannot be undone.'
          : 'End this execution. Keep recorded outputs and start a new run to resume.'}
      </p>
      <p>
        <RecordText>Revision {state === 'Changed' ? 8 : 7}</RecordText> · Maintainer check ·{' '}
        <Stamp date />
      </p>
      <div role="alert" id="reason">
        {state === 'Changed'
          ? 'Consent expired. A second trace was attached. Review both traces before confirming.'
          : state === 'Rejected'
            ? 'Rejected · Only the draft owner can delete it.'
            : state}
      </div>
      <Button
        aria-describedby="reason"
        disabled={busy || state === 'Rejected'}
        onClick={() => {
          set('Submitting')
          setTimeout(() => (failure && !state ? set(failure) : finish()), 900)
        }}
      >
        {state === 'Changed' ? 'Confirm revised proposal' : action}
      </Button>
    </Sheet>
  )
}

import React from 'react'
import { Button } from '../Button/Button'

type Receipt = { id: string; action: string } & (
  | { stage: 'Submitted' | 'Accepted' | 'Executing' | 'Verified' }
  | { stage: 'Delivery unknown'; onLookup: (id: string) => void }
)

export function CommandReceipt(props: Receipt) {
  return (
    <div>
      <p role="status">{props.action} · {props.id} · {props.stage}</p>
      {props.stage === 'Delivery unknown' && (
        <Button type="button" onClick={() => props.onLookup(props.id)}>
          Look up receipt {props.id}
        </Button>
      )}
    </div>
  )
}

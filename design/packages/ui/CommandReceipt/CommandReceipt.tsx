import React from 'react'
import { Button } from '../Button/Button'

type Receipt = {
  /** The receipt's ID. */
  id: string
  /** The command that the receipt is for. */
  action: string
  /** How far the command got. `Delivery unknown` adds a button that looks up the receipt. */
  stage: 'Submitted' | 'Accepted' | 'Executing' | 'Verified' | 'Delivery unknown'
  /** Runs with the receipt's ID when a reader looks it up. The `Delivery unknown` stage requires it, and no other stage uses it. */
  onLookup?: (id: string) => void
} & (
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

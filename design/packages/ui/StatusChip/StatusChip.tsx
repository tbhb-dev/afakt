import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import './StatusChip.css'
const marks = {
  Routine: '→',
  Watch: '!',
  Decision: '⇄',
  Alarm: '1',
  Unknown: '?',
  Ended: '✓',
}
export function StatusChip({
  state,
  children,
}: {
  state: keyof typeof marks
  children?: React.ReactNode
}) {
  return (
    <span className={children == null ? 'chip tbhbdev-label' : 'chip'} data-state={state}>
      <b aria-hidden>{marks[state]}</b>
      <RecordText>{children ?? state}</RecordText>
    </span>
  )
}

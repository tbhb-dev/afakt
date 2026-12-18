import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import './StateChip.css'
const marks = {
  Routine: '→',
  Watch: '!',
  Decision: '⇄',
  Alarm: '1',
  Unknown: '?',
  Ended: '✓',
}
export function StateChip({
  state,
  children,
}: {
  state: keyof typeof marks
  children?: React.ReactNode
}) {
  return (
    <span className={children == null ? 'chip afakt-label' : 'chip'} data-state={state}>
      <b aria-hidden>{marks[state]}</b>
      <RecordText>{children ?? state}</RecordText>
    </span>
  )
}

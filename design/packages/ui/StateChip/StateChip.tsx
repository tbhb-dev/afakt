import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import './StateChip.css'
const marks = {
  Routine: '→',
  Watch: '!',
  Decision: '⇄',
  Unknown: '?',
  Ended: '✓',
}
export function StateChip({
  state,
  children,
}: {
  /** The state, which sets the mark and the color. */
  state: keyof typeof marks
  /** The text to show in place of the state's name. */
  children?: React.ReactNode
}) {
  return (
    <span className={children == null ? 'chip afakt-label' : 'chip'} data-state={state}>
      <b aria-hidden>{marks[state]}</b>
      <RecordText>{children ?? state}</RecordText>
    </span>
  )
}

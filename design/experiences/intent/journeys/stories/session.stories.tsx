import React from 'react'
import { session } from '../../../../_lib/fixtures/sb-c17-journeys'
import { Journey, walk } from '../../../shared/journeys/stories/journey'

export default {
  title: 'Experiences/Intent/Journeys/Resolve an open question in a session and check the agent’s reply',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow={session} start={start} />,
}

export const Question = { args: { start: 'Question' } }
export const Context = { args: { start: 'Context' } }
export const Draft = { args: { start: 'Draft' } }
export const Answer = { args: { start: 'Answer' } }
export const Reply = { args: { start: 'Reply' } }
export const Play = { args: { start: 'Question' }, play: walk(session) }

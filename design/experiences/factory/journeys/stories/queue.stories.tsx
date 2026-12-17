import React from 'react'
import { queue } from '../../../../_lib/fixtures/sb-c17-journeys'
import { Journey, walk } from '../../../shared/journeys/stories/journey'

export default {
  title: 'Experiences/Factory/Journeys/Trace a queue delay to a failed check and verify recovery',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow={queue} start={start} />,
}

export const Queue = { args: { start: 'Queue' } }
export const Check = { args: { start: 'Check' } }
export const Pending = { args: { start: 'Pending' } }
export const Passed = { args: { start: 'Passed' } }
export const Play = { args: { start: 'Queue' }, play: walk(queue) }

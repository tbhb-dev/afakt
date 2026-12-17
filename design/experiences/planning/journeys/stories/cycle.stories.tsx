import React from 'react'
import { cycle } from '../../../../_lib/fixtures/sb-c17-journeys'
import { Journey, walk } from '../../../shared/journeys/stories/journey'

export default {
  title: 'Experiences/Planning/Journeys/Move a blocked card through a cycle and verify its final state',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow={cycle} start={start} />,
}

export const Board = { args: { start: 'Board' } }
export const Dependency = { args: { start: 'Dependency' } }
export const Closed = { args: { start: 'Closed' } }
export const Ready = { args: { start: 'Ready' } }
export const Done = { args: { start: 'Done' } }
export const Play = { args: { start: 'Board' }, play: walk(cycle) }

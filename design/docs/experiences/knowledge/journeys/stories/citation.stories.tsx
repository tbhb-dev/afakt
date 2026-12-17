import React from 'react'
import { SbC17JourneysCitation as citation } from '@afakt/fixtures'
import { Journey, walk } from '../../../shared/journeys/stories/journey'

export default {
  title: 'Experiences/Knowledge/Journeys/Follow a citation from a standard to the decision that supports it',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow={citation} start={start} />,
}

export const Standard = { args: { start: 'Standard' } }
export const Decision = { args: { start: 'Decision' } }
export const Unavailable = { args: { start: 'Unavailable' } }
export const Replacement = { args: { start: 'Replacement' } }
export const Return = { args: { start: 'Return' } }
export const Play = { args: { start: 'Standard' }, play: walk(citation) }

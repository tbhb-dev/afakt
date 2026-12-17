import React from 'react'
import { usage } from '../../../../_lib/fixtures/sb-c17-journeys'
import { Journey, walk } from '../../../shared/journeys/stories/journey'

export default {
  title: 'Experiences/Insights/Journeys/Review a cost increase',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow={usage} start={start} />,
}

export const Explore = { args: { start: 'Explore' } }
export const Saved = { args: { start: 'Saved' } }
export const Coverage = { args: { start: 'Coverage' } }
export const Models = { args: { start: 'Models' } }
export const Charges = { args: { start: 'Charges' } }
export const Gap = { args: { start: 'Gap' } }
export const Report = { args: { start: 'Report' } }
export const Play = { args: { start: 'Explore' }, play: walk(usage) }

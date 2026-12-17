import React from 'react'
import { rollout } from '../../../../_lib/fixtures/sb-c17-journeys'
import { Journey, walk } from '../../../shared/journeys/stories/journey'

export default {
  title: 'Experiences/Products/Journeys/Verify a production rollout',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow={rollout} start={start} />,
}

export const Product = { args: { start: 'Product' } }
export const Release = { args: { start: 'Release' } }
export const Environments = { args: { start: 'Environments' } }
export const Expired = { args: { start: 'Expired' } }
export const Unknown = { args: { start: 'Unknown' } }
export const Fresh = { args: { start: 'Fresh' } }
export const Findings = { args: { start: 'Findings' } }
export const Play = { args: { start: 'Product' }, play: walk(rollout) }

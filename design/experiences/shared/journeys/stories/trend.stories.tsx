import React from 'react'
import { trend } from '../../../../_lib/fixtures/sb-c17-journeys'
import { Journey, walk } from './journey'

export default {
  title: 'Experiences/Shared/Journeys/From a trend to an experiment',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow={trend} start={start} />,
}

export const Baseline = { args: { start: 'Baseline' } }
export const Saved = { args: { start: 'Saved' } }
export const Missing = { args: { start: 'Missing' } }
export const Gap = { args: { start: 'Gap' } }
export const Runs = { args: { start: 'Runs' } }
export const Proposal = { args: { start: 'Proposal' } }
export const Review = { args: { start: 'Review' } }
export const Adoption = { args: { start: 'Adoption' } }
export const Result = { args: { start: 'Result' } }
export const Recorded = { args: { start: 'Recorded' } }
export const Worse = { args: { start: 'Worse' } }
export const Investigation = { args: { start: 'Investigation' } }
export const Play = { args: { start: 'Baseline' }, play: walk(trend) }

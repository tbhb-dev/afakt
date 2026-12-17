import React from 'react'
import { recovery } from '../../../../_lib/fixtures/sb-c17-journeys'
import { Journey, walk } from './journey'

export default {
  title: 'Experiences/Shared/Journeys/From alarm to decision',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow={recovery} start={start} />,
}

export const Active = { args: { start: 'Active' } }
export const Unrecognized = { args: { start: 'Unrecognized' } }
export const Recognized = { args: { start: 'Recognized' } }
export const Acknowledged = { args: { start: 'Acknowledged' } }
export const Stale = { args: { start: 'Stale' } }
export const Probe = { args: { start: 'Probe' } }
export const Incident = { args: { start: 'Incident' } }
export const Review = { args: { start: 'Review' } }
export const Decision = { args: { start: 'Decision' } }
export const Problem = { args: { start: 'Problem' } }
export const Runbook = { args: { start: 'Runbook' } }
export const Uncertain = { args: { start: 'Uncertain' } }
export const Receipt = { args: { start: 'Receipt' } }
export const Quiet = { args: { start: 'Quiet' } }
export const Regression = { args: { start: 'Regression' } }
export const History = { args: { start: 'History' } }
export const Play = { args: { start: 'Active' }, play: walk(recovery) }

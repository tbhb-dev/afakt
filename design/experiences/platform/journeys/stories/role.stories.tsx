import React from 'react'
import { role } from '../../../../_lib/fixtures/sb-c17-journeys'
import { Journey, walk } from '../../../shared/journeys/stories/journey'

export default {
  title: 'Experiences/Platform/Journeys/Preview a role change and verify access after approval',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow={role} start={start} />,
}

export const Account = { args: { start: 'Account' } }
export const Preview = { args: { start: 'Preview' } }
export const Pending = { args: { start: 'Pending' } }
export const Approved = { args: { start: 'Approved' } }
export const Review = { args: { start: 'Review' } }
export const Effective = { args: { start: 'Effective' } }
export const Play = { args: { start: 'Account' }, play: walk(role) }

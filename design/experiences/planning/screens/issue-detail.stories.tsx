import React from 'react'
import { ScreenShell, stateStory } from '../../../_lib/screen-state'
import { IssueDetail } from './issue-detail'

export default {
  title: 'Experiences/Planning/Screens/Issue detail',
  component: IssueDetail,
  parameters: { layout: 'fullscreen' },
  render: (args, context) => (
    <ScreenShell defaultCollapsed={context.name === 'Collapsed'} showHeading={false}>
      <IssueDetail {...args} />
    </ScreenShell>
  ),
}

export const Typical = { args: { scenario: 'typical' } }
export const Busy = { args: { scenario: 'busy' } }
export const Early = { args: { scenario: 'early' } }
export const Collapsed = { args: { scenario: 'typical' } }

export const Loading = stateStory(Typical, 'Loading')
export const Empty = stateStory(Typical, 'Empty', 'missing')
export const Error = { args: { scenario: 'typical', failed: true } }
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')
export const AlarmFlood = stateStory(Typical, 'AlarmFlood')

export const RefusedTransition = { args: { scenario: 'early', refused: true } }
export const RefusedVerification = { args: { scenario: 'early', readiness: 'Ready', refused: true } }
export const Duplicate = { args: { scenario: 'typical', duplicate: true } }
export const BlockedByLinks = { args: { scenario: 'busy' } }
export const Phone = { ...Typical, globals: { viewport: { value: 'mobile1', isRotated: false } } }

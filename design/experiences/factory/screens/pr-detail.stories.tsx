import React from 'react'
import { ScreenShell, stateStory } from '../../../_lib/screen-state'
import { PRDetail } from './pr-detail'

export default {
  title: 'Experiences/Factory/Screens/PR detail',
  component: PRDetail,
  parameters: { layout: 'fullscreen' },
  render: (args, context) => (
    <ScreenShell defaultCollapsed={context.name === 'Collapsed'} defaultCurrent="Pull requests" showHeading={false}>
      <PRDetail {...args} />
    </ScreenShell>
  ),
}

export const Typical = { args: { scenario: 'typical' } }
export const Busy = { args: { scenario: 'busy' } }
export const Phone = {
  ...Busy,
  globals: { viewport: { value: 'mobile1', isRotated: false } },
}
export const Early = { args: { scenario: 'early' } }
export const Collapsed = { args: { scenario: 'typical' } }

export const Loading = stateStory(Typical, 'Loading')
export const Empty = stateStory(Typical, 'Empty')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')
export const AlarmFlood = stateStory(Typical, 'AlarmFlood')

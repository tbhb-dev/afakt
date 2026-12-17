import React from 'react'
import { ScreenShell, stateStory } from '../../../_lib/screen-state'
import { IssueList } from './issue-list'
export default { title: 'Experiences/Planning/Screens/Issue list', component: IssueList,
  parameters: { layout: 'fullscreen' },
  render: args => <ScreenShell><IssueList {...args} /></ScreenShell>,
}
export const Typical = {}
export const EachStatus = { name: 'Each status', args: { initialStatus: 'All' } }
export const BlockedByLinks = { args: { initialBlocked: 'Yes' } }
export const Duplicate = { args: { initialStatus: 'Duplicate' } }
export const Phone = { globals: { viewport: { value: 'mobile1', isRotated: false } } }
export const View = Typical
export const Screen = () => (
  <ScreenShell>
    <IssueList />
  </ScreenShell>
)
Screen.parameters = { layout: 'fullscreen' }

export const Loading = stateStory(Screen, 'Loading')
export const Empty = { args: { initialStatus: 'Done', initialBlocked: 'Yes' } }
export const Error = stateStory(Screen, 'Error', 'statuses')
export const StaleData = stateStory(Screen, 'StaleData')
export const PermissionDenied = stateStory(Screen, 'PermissionDenied')
export const ReadOnly = stateStory(Screen, 'ReadOnly')
export const AlarmFlood = stateStory(Screen, 'AlarmFlood')
export const EveryIssueBlocked = { args: { allBlocked: true } }

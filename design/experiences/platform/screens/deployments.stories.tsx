import { stateStory } from '../../../_lib/screen-state'
import { screen } from './platform'

export default {
  title: 'Experiences/Platform/Screens/Deployments',
  parameters: { layout: 'fullscreen' },
}

export const Typical = screen('deployments', 'Typical')
export const Busy = screen('deployments', 'Busy')
export const Empty = screen('deployments', 'Empty')

export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')
export const AlarmFlood = stateStory(Typical, 'AlarmFlood')

export const Baking = screen('deployments', 'Baking')
export const StaleComponent = screen('deployments', 'Stale')
export const PromotionBlocked = screen('deployments', 'Blocked')
export const Rollback = screen('deployments', 'Rollback')
export const Phone = {
  ...StaleComponent,
  globals: { viewport: { value: 'mobile1', isRotated: false } },
}

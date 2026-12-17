import { stateStory } from '../../../_lib/screen-state'
import { screen } from './platform'

export default {
  title: 'Experiences/Platform/Screens/Credentials and access',
  parameters: { layout: 'fullscreen' },
}

export const Typical = screen('credentials', 'Typical')
export const Busy = screen('credentials', 'Busy')
export const Empty = screen('credentials', 'Empty')

export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')
export const AlarmFlood = stateStory(Typical, 'AlarmFlood')

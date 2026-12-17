import { stateStory } from '../../../_lib/screen-state'
import { screen } from './platform'

export default {
  title: 'Experiences/Platform/Screens/Configuration and flags',
  parameters: { layout: 'fullscreen' },
}

export const Typical = screen('configuration', 'Typical')
export const Busy = screen('configuration', 'Busy')
export const Empty = screen('configuration', 'Empty')

export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')
export const AlarmFlood = stateStory(Typical, 'AlarmFlood')

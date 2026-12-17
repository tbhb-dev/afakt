import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { Planning } from './planning'

export default {
  title: 'Experiences/Planning/Screens/Roadmap',
  parameters: { layout: 'fullscreen' },
}
export const Typical = () => <Planning screen="Roadmap" mode="Typical" />
export const Busy = () => <Planning screen="Roadmap" mode="Busy" />
export const Empty = () => <Planning screen="Roadmap" mode="Empty" />

export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')
export const AlarmFlood = stateStory(Typical, 'AlarmFlood')

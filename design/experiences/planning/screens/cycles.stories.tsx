import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { Planning } from './planning'

export default {
  title: 'Experiences/Planning/Screens/Cycles',
  parameters: { layout: 'fullscreen' },
}
export const Typical = () => <Planning screen="Cycles" mode="Typical" />
export const Busy = () => <Planning screen="Cycles" mode="Busy" />
export const Empty = () => <Planning screen="Cycles" mode="Empty" />

export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')
export const AlarmFlood = stateStory(Typical, 'AlarmFlood')

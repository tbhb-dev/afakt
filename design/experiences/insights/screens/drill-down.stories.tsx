import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { Insights } from './insights'

export default {
  title: 'Experiences/Insights/Screens/Inspect contributors',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Insights page="drill-down" state="typical" />
export const SparseData = () => <Insights page="drill-down" state="sparse" />
export const MissingData = () => <Insights page="drill-down" state="missing" />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = stateStory(Typical, 'Empty')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')

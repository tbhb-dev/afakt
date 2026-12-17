import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { Insights } from './insights'

export default {
  title: 'Experiences/Insights/Screens/Overview',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Insights page="overview" state="typical" />
export const SparseData = () => <Insights page="overview" state="sparse" />
export const MissingData = () => <Insights page="overview" state="missing" />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = stateStory(Typical, 'Empty')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')

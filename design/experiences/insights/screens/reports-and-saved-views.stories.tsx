import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { Insights } from './insights'

export default {
  title: 'Experiences/Insights/Screens/Reports and saved views',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Insights page="reports-and-saved-views" state="typical" />
export const SparseData = () => <Insights page="reports-and-saved-views" state="sparse" />
export const MissingData = () => <Insights page="reports-and-saved-views" state="missing" />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = stateStory(Typical, 'Empty')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')

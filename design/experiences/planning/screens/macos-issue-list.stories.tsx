import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { NativeIssues } from './native-issues'

export default {
  title: 'Experiences/Planning/Screens/macOS/Issue list',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <NativeIssues />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = () => <NativeIssues noMatches />
export const Error = stateStory(Typical, 'Error', 'statuses')
export const EveryIssueBlocked = () => <NativeIssues allBlocked />

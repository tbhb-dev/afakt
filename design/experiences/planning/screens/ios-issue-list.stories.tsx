import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { NativeIssues } from './native-issues'

export default {
  title: 'Experiences/Planning/Screens/iOS/Issue list',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <NativeIssues phone />
export const LargeText = () => <NativeIssues phone large />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = () => <NativeIssues phone noMatches />
export const Error = stateStory(Typical, 'Error', 'statuses')
export const EveryIssueBlocked = () => <NativeIssues phone allBlocked />

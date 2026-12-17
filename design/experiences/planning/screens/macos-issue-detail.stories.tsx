import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { NativeIssues } from './native-issues'

export default {
  title: 'Experiences/Planning/Screens/macOS/Issue detail',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <NativeIssues detail />
export const RefusedTransition = () => <NativeIssues detail refused />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = stateStory(Typical, 'Empty', 'missing')
export const Error = () => <NativeIssues detail failed />

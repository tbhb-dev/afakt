import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { NativeIssues } from './native-issues'

export default {
  title: 'Experiences/Planning/Screens/iOS/Issue detail',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <NativeIssues phone detail />
export const RefusedTransition = () => <NativeIssues phone detail refused />
export const LargeText = () => <NativeIssues phone large detail />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = stateStory(Typical, 'Empty', 'missing')
export const Error = () => <NativeIssues phone detail failed />

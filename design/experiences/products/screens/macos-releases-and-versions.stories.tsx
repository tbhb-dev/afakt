import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { NativeProducts } from './native-products'

export default {
  title: 'Experiences/Products/Screens/macOS/Releases and versions',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <NativeProducts releases="Typical" />
export const AttestationRetry = () => <NativeProducts releases="Retry" />
export const FailedPull = () => <NativeProducts releases="Failed" />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = () => <NativeProducts releases="Empty" />
export const Error = stateStory(Typical, 'Error', 'registry')

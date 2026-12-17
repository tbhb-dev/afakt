import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { NativeProducts } from './native-products'

export default {
  title: 'Experiences/Products/Screens/iOS/Releases and versions',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <NativeProducts phone releases="Typical" />
export const AttestationRetry = () => <NativeProducts phone releases="Retry" />
export const FailedPull = () => <NativeProducts phone releases="Failed" />
export const LargeText = () => <NativeProducts phone large releases="Typical" />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = () => <NativeProducts phone releases="Empty" />
export const Error = stateStory(Typical, 'Error', 'registry')

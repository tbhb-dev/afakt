import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { NativeProducts } from './native-products'

export default {
  title: 'Experiences/Products/Screens/iOS/Environments and deployments',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <NativeProducts phone deployments="Typical" />
export const StaleComponent = () => <NativeProducts phone deployments="Stale" />
export const PromotionBlocked = () => <NativeProducts phone deployments="Blocked" />
export const LargeText = () => <NativeProducts phone large deployments="Typical" />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = () => <NativeProducts phone deployments="Empty" />
export const Error = stateStory(Typical, 'Error', 'agent')
export const LockReadError = stateStory(Typical, 'Error', 'lock')

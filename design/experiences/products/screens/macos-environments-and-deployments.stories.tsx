import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { NativeProducts } from './native-products'

export default {
  title: 'Experiences/Products/Screens/macOS/Environments and deployments',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <NativeProducts deployments="Typical" />
export const StaleComponent = () => <NativeProducts deployments="Stale" />
export const PromotionBlocked = () => <NativeProducts deployments="Blocked" />

export const Loading = stateStory(Typical, 'Loading')
export const Empty = () => <NativeProducts deployments="Empty" />
export const Error = stateStory(Typical, 'Error', 'agent')
export const LockReadError = stateStory(Typical, 'Error', 'lock')

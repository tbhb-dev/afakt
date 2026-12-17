import React from 'react'
import { stateStory } from '../../../_lib/screen-state'
import { Products } from './products'

export default {
  title: 'Experiences/Products/Screens/Environments and deployments',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Products initial="Environments and deployments" />
export const Busy = () => <Products initial="Environments and deployments" busy />
export const Empty = () => <Products initial="Environments and deployments" empty />
export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error', 'agent')
export const StaleData = stateStory(
  () => <Products initial="Environments and deployments" stale />,
  'StaleData',
)
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')

export const Baking = () => <Products initial="Environments and deployments" promotionState="Baking" />
export const StaleComponent = () => <Products initial="Environments and deployments" promotionState="Stale" />
export const PromotionBlocked = () => <Products initial="Environments and deployments" promotionState="Blocked" />
export const Rollback = () => <Products initial="Environments and deployments" promotionState="Rollback" />
export const Phone = {
  render: StaleComponent,
  globals: { viewport: { value: 'mobile1', isRotated: false } },
}
export const LockReadError = stateStory(Typical, 'Error', 'lock')

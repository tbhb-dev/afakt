import React from 'react'
import { stateStory } from '../../../_lib/screen-state'
import { Products } from './products'

export default {
  title: 'Experiences/Products/Screens/Releases and versions',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Products initial="Releases and versions" />
export const Busy = () => <Products initial="Releases and versions" busy />
export const Empty = () => <Products initial="Releases and versions" empty />
export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error', 'registry')
export const StaleData = stateStory(() => <Products initial="Releases and versions" stale />, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')

export const Building = () => <Products initial="Releases and versions" releaseState="Building" />
export const AttestationRetry = () => <Products initial="Releases and versions" releaseState="Retry" />
export const FailedPull = () => <Products initial="Releases and versions" releaseState="Failed" />
export const NotDeployed = () => <Products initial="Releases and versions" releaseState="Ready" />
export const Phone = {
  render: Typical,
  globals: { viewport: { value: 'mobile1', isRotated: false } },
}

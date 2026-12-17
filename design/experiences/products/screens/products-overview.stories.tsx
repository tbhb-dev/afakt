import React from 'react'
import { stateStory } from '../../../_lib/screen-state'
import { Products } from './products'

export default {
  title: 'Experiences/Products/Screens/Products overview',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Products initial="Products overview" />
export const Busy = () => <Products initial="Products overview" busy />
export const Empty = () => <Products initial="Products overview" empty />
export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(() => <Products initial="Products overview" stale />, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')

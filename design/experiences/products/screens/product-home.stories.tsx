import React from 'react'
import { stateStory } from '../../../_lib/screen-state'
import { Products } from './products'

export default {
  title: 'Experiences/Products/Screens/Product home',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Products initial="Product home" />
export const Busy = () => <Products initial="Product home" busy />
export const Empty = () => <Products initial="Product home" empty />
export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(() => <Products initial="Product home" stale />, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')

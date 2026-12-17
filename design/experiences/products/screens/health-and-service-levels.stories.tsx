import React from 'react'
import { stateStory } from '../../../_lib/screen-state'
import { Products } from './products'

export default {
  title: 'Experiences/Products/Screens/Health and service levels',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Products initial="Health and service levels" />
export const Busy = () => <Products initial="Health and service levels" busy />
export const Empty = () => <Products initial="Health and service levels" empty />
export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(() => <Products initial="Health and service levels" stale />, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')

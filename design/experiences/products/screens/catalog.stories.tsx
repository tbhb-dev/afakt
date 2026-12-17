import React from 'react'
import { stateStory } from '../../../_lib/screen-state'
import { Products } from './products'

export default {
  title: 'Experiences/Products/Screens/Catalog',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Products initial="Catalog" />
export const Busy = () => <Products initial="Catalog" busy />
export const Empty = () => <Products initial="Catalog" empty />
export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(() => <Products initial="Catalog" stale />, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')

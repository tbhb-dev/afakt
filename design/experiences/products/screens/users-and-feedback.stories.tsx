import React from 'react'
import { stateStory } from '../../../_lib/screen-state'
import { Products } from './products'

export default {
  title: 'Experiences/Products/Screens/Users and feedback',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Products initial="Users and feedback" />
export const Busy = () => <Products initial="Users and feedback" busy />
export const Empty = () => <Products initial="Users and feedback" empty />
export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(() => <Products initial="Users and feedback" stale />, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')

import React from 'react'
import { MacAccount } from './native-account'

export default {
  title: 'Experiences/Platform/Screens/macOS/Account',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <MacAccount state="typical" />
export const Empty = () => <MacAccount state="empty" />
export const Loading = () => <MacAccount state="loading" />
export const Error = () => <MacAccount state="error" />

import React from 'react'
import { SignIn } from './window'

export default {
  title: 'Platforms/macOS/Sign-in',
  parameters: { layout: 'fullscreen' },
}

export const DeviceApproval = () => <SignIn />
export const OnWake = () => <SignIn wake />

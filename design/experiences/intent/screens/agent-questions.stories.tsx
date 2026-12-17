import React from 'react'
import { Intent } from './intent'

export default {
  title: 'Experiences/Intent/Screens/Agent questions',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Intent page="Agent questions" state="Typical" />
export const Busy = () => <Intent page="Agent questions" state="Busy" />
export const Empty = () => <Intent page="Agent questions" state="Empty" />
export const Loading = () => <Intent page="Agent questions" state="Loading" />
export const Error = () => <Intent page="Agent questions" state="Error" />
export const StaleData = () => (
  <Intent page="Agent questions" state="StaleData" />
)
export const PermissionDenied = () => (
  <Intent page="Agent questions" state="PermissionDenied" />
)
export const ReadOnly = () => <Intent page="Agent questions" state="ReadOnly" />

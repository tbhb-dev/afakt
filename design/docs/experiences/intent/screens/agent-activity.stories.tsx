import React from 'react'
import { Intent } from './intent'

export default {
  title: 'Experiences/Intent/Screens/Agent activity',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Intent page="Agent activity" state="Typical" />
export const Busy = () => <Intent page="Agent activity" state="Busy" />
export const Empty = () => <Intent page="Agent activity" state="Empty" />
export const Loading = () => <Intent page="Agent activity" state="Loading" />
export const Error = () => <Intent page="Agent activity" state="Error" />
export const StaleData = () => (
  <Intent page="Agent activity" state="StaleData" />
)
export const PermissionDenied = () => (
  <Intent page="Agent activity" state="PermissionDenied" />
)
export const ReadOnly = () => <Intent page="Agent activity" state="ReadOnly" />

import React from 'react'
import { Intent } from './intent'

export default {
  title: 'Experiences/Intent/Screens/Background runs and sessions',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => (
  <Intent page="Background runs and sessions" state="Typical" />
)
export const Busy = () => (
  <Intent page="Background runs and sessions" state="Busy" />
)
export const Empty = () => (
  <Intent page="Background runs and sessions" state="Empty" />
)
export const Loading = () => (
  <Intent page="Background runs and sessions" state="Loading" />
)
export const Error = () => (
  <Intent page="Background runs and sessions" state="Error" />
)
export const StaleData = () => (
  <Intent page="Background runs and sessions" state="StaleData" />
)
export const PermissionDenied = () => (
  <Intent page="Background runs and sessions" state="PermissionDenied" />
)
export const ReadOnly = () => (
  <Intent page="Background runs and sessions" state="ReadOnly" />
)
export const Phone = {
  render: Typical,
  globals: { viewport: { value: 'mobile1', isRotated: false } },
}

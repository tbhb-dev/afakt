import React from 'react'
import { Knowledge } from './knowledge'

export default {
  title: 'Experiences/Knowledge/Screens/Decision records',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Knowledge page="Decision records" state="Typical" />
export const Busy = () => <Knowledge page="Decision records" state="Busy" />
export const Empty = () => <Knowledge page="Decision records" state="Empty" />
export const Loading = () => <Knowledge page="Decision records" state="Loading" />
export const Error = () => <Knowledge page="Decision records" state="Error" />
export const StaleData = () => <Knowledge page="Decision records" state="StaleData" />
export const PermissionDenied = () => <Knowledge page="Decision records" state="PermissionDenied" />
export const ReadOnly = () => <Knowledge page="Decision records" state="ReadOnly" />

import React from 'react'
import { Knowledge } from './knowledge'

export default {
  title: 'Experiences/Knowledge/Screens/Citations',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Knowledge page="Citations" state="Typical" />
export const Busy = () => <Knowledge page="Citations" state="Busy" />
export const Empty = () => <Knowledge page="Citations" state="Empty" />
export const Loading = () => <Knowledge page="Citations" state="Loading" />
export const Error = () => <Knowledge page="Citations" state="Error" />
export const StaleData = () => <Knowledge page="Citations" state="StaleData" />
export const PermissionDenied = () => <Knowledge page="Citations" state="PermissionDenied" />
export const ReadOnly = () => <Knowledge page="Citations" state="ReadOnly" />

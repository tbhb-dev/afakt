import React from 'react'
import { Knowledge } from './knowledge'

export default {
  title: 'Experiences/Knowledge/Screens/Knowledge overview',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Knowledge page="Knowledge overview" state="Typical" />
export const Busy = () => <Knowledge page="Knowledge overview" state="Busy" />
export const Empty = () => <Knowledge page="Knowledge overview" state="Empty" />
export const Loading = () => <Knowledge page="Knowledge overview" state="Loading" />
export const Error = () => <Knowledge page="Knowledge overview" state="Error" />
export const StaleData = () => <Knowledge page="Knowledge overview" state="StaleData" />
export const PermissionDenied = () => <Knowledge page="Knowledge overview" state="PermissionDenied" />
export const ReadOnly = () => <Knowledge page="Knowledge overview" state="ReadOnly" />

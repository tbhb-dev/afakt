import React from 'react'
import { Knowledge } from './knowledge'

export default {
  title: 'Experiences/Knowledge/Screens/Search and browse',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Knowledge page="Search and browse" state="Typical" />
export const Busy = () => <Knowledge page="Search and browse" state="Busy" />
export const Empty = () => <Knowledge page="Search and browse" state="Empty" />
export const Loading = () => <Knowledge page="Search and browse" state="Loading" />
export const Error = () => <Knowledge page="Search and browse" state="Error" />
export const StaleData = () => <Knowledge page="Search and browse" state="StaleData" />
export const PermissionDenied = () => <Knowledge page="Search and browse" state="PermissionDenied" />
export const ReadOnly = () => <Knowledge page="Search and browse" state="ReadOnly" />

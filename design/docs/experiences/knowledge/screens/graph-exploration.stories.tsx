import React from 'react'
import { Knowledge } from './knowledge'

export default {
  title: 'Experiences/Knowledge/Screens/Graph exploration',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Knowledge page="Graph exploration" state="Typical" />
export const Busy = () => <Knowledge page="Graph exploration" state="Busy" />
export const Empty = () => <Knowledge page="Graph exploration" state="Empty" />
export const Loading = () => <Knowledge page="Graph exploration" state="Loading" />
export const Error = () => <Knowledge page="Graph exploration" state="Error" />
export const StaleData = () => <Knowledge page="Graph exploration" state="StaleData" />
export const PermissionDenied = () => <Knowledge page="Graph exploration" state="PermissionDenied" />
export const ReadOnly = () => <Knowledge page="Graph exploration" state="ReadOnly" />

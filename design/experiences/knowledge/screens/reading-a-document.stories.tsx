import React from 'react'
import { Knowledge } from './knowledge'

export default {
  title: 'Experiences/Knowledge/Screens/Reading a document',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Knowledge page="Reading a document" state="Typical" />
export const Busy = () => <Knowledge page="Reading a document" state="Busy" />
export const Empty = () => <Knowledge page="Reading a document" state="Empty" />
export const Loading = () => <Knowledge page="Reading a document" state="Loading" />
export const Error = () => <Knowledge page="Reading a document" state="Error" />
export const StaleData = () => <Knowledge page="Reading a document" state="StaleData" />
export const PermissionDenied = () => <Knowledge page="Reading a document" state="PermissionDenied" />
export const ReadOnly = () => <Knowledge page="Reading a document" state="ReadOnly" />

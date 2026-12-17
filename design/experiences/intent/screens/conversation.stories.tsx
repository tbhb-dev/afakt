import React from 'react'
import { Intent } from './intent'

export default {
  title: 'Experiences/Intent/Screens/Conversation',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Intent page="Conversation" state="Typical" />
export const Busy = () => <Intent page="Conversation" state="Busy" />
export const Empty = () => <Intent page="Conversation" state="Empty" />
export const Loading = () => <Intent page="Conversation" state="Loading" />
export const Error = () => <Intent page="Conversation" state="Error" />
export const StaleData = () => <Intent page="Conversation" state="StaleData" />
export const PermissionDenied = () => (
  <Intent page="Conversation" state="PermissionDenied" />
)
export const ReadOnly = () => <Intent page="Conversation" state="ReadOnly" />

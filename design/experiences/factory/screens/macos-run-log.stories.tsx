import React from 'react'
import { MacLog } from './native-review'

export default {
  title: 'Experiences/Factory/Screens/macOS/Run log',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <MacLog state="typical" />
export const Empty = () => <MacLog state="empty" />
export const Loading = () => <MacLog state="loading" />
export const Error = () => <MacLog state="error" />

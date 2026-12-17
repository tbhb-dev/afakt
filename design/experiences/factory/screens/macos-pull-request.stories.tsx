import React from 'react'
import { MacReview } from './native-review'

export default {
  title: 'Experiences/Factory/Screens/macOS/Pull request',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <MacReview state="typical" />
export const Empty = () => <MacReview state="empty" />
export const Loading = () => <MacReview state="loading" />
export const Error = () => <MacReview state="error" />

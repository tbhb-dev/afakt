import React from 'react'
import { Phone } from '../../factory/screens/native-review'
import { Profile } from '../../platform/screens/native-account'

export default {
  title: 'Experiences/Factory/Screens/iOS/Run log',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Phone start="Run" state="typical" profile={<Profile state="typical" />} />
export const Empty = () => <Phone start="Run" state="empty" profile={<Profile state="empty" />} />
export const Loading = () => <Phone start="Run" state="loading" profile={<Profile state="loading" />} />
export const Error = () => <Phone start="Run" state="error" profile={<Profile state="error" />} />
export const LargeText = () => <Phone start="Run" state="typical" large profile={<Profile state="typical" />} />

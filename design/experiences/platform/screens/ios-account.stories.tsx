import React from 'react'
import { Phone } from '../../factory/screens/native-review'
import { Profile } from '../../platform/screens/native-account'

export default {
  title: 'Experiences/Platform/Screens/iOS/Account',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Phone start="Profile" state="typical" profile={<Profile state="typical" />} />
export const Empty = () => <Phone start="Profile" state="empty" profile={<Profile state="empty" />} />
export const Loading = () => <Phone start="Profile" state="loading" profile={<Profile state="loading" />} />
export const Error = () => <Phone start="Profile" state="error" profile={<Profile state="error" />} />
export const LargeText = () => <Phone start="Profile" state="typical" large profile={<Profile state="typical" />} />

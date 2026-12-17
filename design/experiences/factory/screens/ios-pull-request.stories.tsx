import React from 'react'
import { Phone } from '../../factory/screens/native-review'
import { Profile } from '../../platform/screens/native-account'

export default {
  title: 'Experiences/Factory/Screens/iOS/Pull request',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Phone start="Changes" state="typical" profile={<Profile state="typical" />} />
export const Empty = () => <Phone start="Changes" state="empty" profile={<Profile state="empty" />} />
export const Loading = () => <Phone start="Changes" state="loading" profile={<Profile state="loading" />} />
export const Error = () => <Phone start="Changes" state="error" profile={<Profile state="error" />} />
export const LargeText = () => <Phone start="Changes" state="typical" large profile={<Profile state="typical" />} />

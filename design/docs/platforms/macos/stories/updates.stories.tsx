import React from 'react'
import { MacWindow } from './window'

export default {
  title: 'Platforms/macOS/Notifications and updates',
  parameters: { layout: 'fullscreen' },
}

export const LiveIncident = () => <MacWindow page="updates" />

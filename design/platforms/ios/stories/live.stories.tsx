import React from 'react'
import { Preview } from './preview'

export default {
  title: 'Platforms/iOS/Live updates and notifications',
  parameters: { layout: 'fullscreen' },
}

export const IPhone = { name: 'iPhone', render: () => <Preview page="live" /> }
export const IPad = { name: 'iPad', render: () => <Preview page="live" tablet /> }

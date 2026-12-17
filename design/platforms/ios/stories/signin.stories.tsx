import React from 'react'
import { Preview } from './preview'

export default {
  title: 'Platforms/iOS/Sign in',
  parameters: { layout: 'fullscreen' },
}

export const IPhone = { name: 'iPhone', render: () => <Preview page="signin" /> }
export const IPad = { name: 'iPad', render: () => <Preview page="signin" tablet /> }

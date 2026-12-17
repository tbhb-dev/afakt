import React from 'react'
import { Preview } from './preview'

export default {
  title: 'Platforms/iOS/App shell and navigation',
  parameters: { layout: 'fullscreen' },
}

export const IPhone = { name: 'iPhone', render: () => <Preview page="shell" /> }
export const IPad = { name: 'iPad', render: () => <Preview page="shell" tablet /> }

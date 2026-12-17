import React from 'react'
import { Preview } from './preview'

export default {
  title: 'Platforms/iOS/Input and keyboard',
  parameters: { layout: 'fullscreen' },
}

export const IPhone = { name: 'iPhone', render: () => <Preview page="input" /> }
export const IPad = { name: 'iPad', render: () => <Preview page="input" tablet /> }

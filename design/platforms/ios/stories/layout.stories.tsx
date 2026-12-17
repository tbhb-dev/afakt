import React from 'react'
import { Preview } from './preview'

export default {
  title: 'Platforms/iOS/Layout and size classes',
  parameters: { layout: 'fullscreen' },
}

export const IPhone = { name: 'iPhone', render: () => <Preview page="layout" /> }
export const IPad = { name: 'iPad', render: () => <Preview page="layout" tablet /> }

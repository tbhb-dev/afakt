import React from 'react'
import { MacWindow } from './window'

export default {
  title: 'Platforms/macOS/Layout and size classes',
  parameters: { layout: 'fullscreen' },
}

export const Compact = () => <MacWindow page="layout" size="compact" />
export const Regular = () => <MacWindow page="layout" size="regular" />
export const Wide = () => <MacWindow page="layout" size="wide" />

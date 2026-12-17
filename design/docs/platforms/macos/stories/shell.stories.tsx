import React from 'react'
import { MacWindow } from './window'

export default {
  title: 'Platforms/macOS/App shell and navigation',
  parameters: { layout: 'fullscreen' },
}

export const SourceList = () => <MacWindow page="shell" size="wide" />

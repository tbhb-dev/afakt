import React from 'react'
import { MacWindow } from './window'

export default {
  title: 'Platforms/macOS/Input and keyboard',
  parameters: { layout: 'fullscreen' },
}

export const ShortcutOverlay = () => <MacWindow page="keyboard" />

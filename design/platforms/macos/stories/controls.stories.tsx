import React from 'react'
import { MacWindow } from './window'

export default {
  title: 'Platforms/macOS/Controls',
  parameters: { layout: 'fullscreen' },
}

export const NativeControls = () => <MacWindow page="controls" />

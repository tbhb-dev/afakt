import React from 'react'
import { NativeHealth } from './health-management'

export default {
  title: 'Experiences/Factory/Screens/iOS/Health management',
  parameters: { layout: 'fullscreen' },
}

export const Nominal = () => <NativeHealth phone index={2} />
export const Degraded = () => <NativeHealth phone />
export const Safe = () => <NativeHealth phone index={4} />
export const Stop = () => <NativeHealth phone index={5} />
export const AlarmDetail = () => <NativeHealth phone start="Alarm detail" />
export const Shelved = () => <NativeHealth phone start="Alarm detail" shelved />
export const FracasRecord = () => <NativeHealth phone start="FRACAS record" />
export const LargeText = () => <NativeHealth phone large index={5} />

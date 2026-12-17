import React from 'react'
import { NativeHealth } from './health-management'

export default {
  title: 'Experiences/Factory/Screens/macOS/Health management',
  parameters: { layout: 'fullscreen' },
}

export const Nominal = () => <NativeHealth index={2} />
export const Degraded = () => <NativeHealth />
export const Safe = () => <NativeHealth index={4} />
export const Stop = () => <NativeHealth index={5} />
export const AlarmDetail = () => <NativeHealth start="Alarm detail" />
export const Shelved = () => <NativeHealth start="Alarm detail" shelved />
export const FracasRecord = () => <NativeHealth start="FRACAS record" />

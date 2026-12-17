import React from 'react'
import { Alarm, Fracas, Health } from './health-management'

export default {
  title: 'Experiences/Factory/Screens/Health management',
  parameters: { layout: 'fullscreen' },
}

export const Nominal = () => <Health index={2} />
export const Degraded = () => <Health />
export const Safe = () => <Health index={4} />
export const Stop = () => <Health index={5} />
export const AlarmDetail = () => <Alarm />
export const Shelved = () => <Alarm initial />
export const FracasRecord = () => <Fracas />

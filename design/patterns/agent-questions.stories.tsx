import React from 'react'
import { Question } from './agent-questions'

export default {
  title: 'Patterns/Agent questions',
  parameters: { layout: 'fullscreen' },
}
export const Required = () => <Question />
export const OptionalComparison = () => <Question many />
export const ChangedPremise = () => <Question changed />

import React from 'react'
import { HoldFactory } from './HoldFactory'

export default { title: 'Components/Hold factory', component: HoldFactory }

export const Default = () => {
  const [submitted, setSubmitted] = React.useState(false)
  return submitted
    ? <p role="status">Hold submitted for North</p>
    : <HoldFactory factory="North" onConfirm={() => setSubmitted(true)} />
}

import React from 'react'
import { ReviewVerdict } from './ReviewVerdict'

export default { title: 'Components/Review verdict', component: ReviewVerdict }

export const Default = () => (
  <ul>
    <li><ReviewVerdict reviewer="Lee" verdict="Approved" /></li>
    <li><ReviewVerdict reviewer="Sam" verdict="Changes requested" /></li>
    <li><ReviewVerdict reviewer="Jo" verdict="Pending" /></li>
  </ul>
)

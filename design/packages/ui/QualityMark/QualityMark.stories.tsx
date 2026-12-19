import React from 'react'
import { QualityMark } from './QualityMark'

export default { tags: ['experimental'], title: 'Components/Quality mark', component: QualityMark }

export const Default = () => (
  <ul>
    <li>Budget remaining 12 h · <QualityMark quality="Stale" /></li>
    <li>Queue time · <QualityMark quality="Unknown" /></li>
    <li>Reports 3 of 5 · <QualityMark quality="Partial" /></li>
    <li>Wait 15 min · <QualityMark quality="Estimated" /></li>
  </ul>
)

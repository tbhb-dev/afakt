// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The mark follows the value and unit. A current, complete reading has none.
import { QualityMark } from './QualityMark'

export default function QualifiedReadings() {
  return (
    <ul>
      <li>Queue age 12 min</li>
      <li>Queue age 45 min <QualityMark quality="Stale" /> · sampled 14:02 UTC</li>
      <li>Runner slots — <QualityMark quality="Unknown" /></li>
      <li>Build minutes 380 <QualityMark quality="Partial" /></li>
      <li>Cost this week $42 <QualityMark quality="Estimated" /></li>
    </ul>
  )
}

import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import '../Designed/Designed.css'
export function Disclosure({
  reason,
  summary,
  children,
}: {
  reason: string
  summary: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <section>
      <p><RecordText>{reason}</RecordText></p>
      <details>
        <summary><RecordText>{summary}</RecordText></summary>
        {children}
      </details>
    </section>
  )
}

import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import '../Designed/Designed.css'
export function Disclosure({
  reason,
  summary,
  children,
}: {
  /** The text that always shows, above the summary. */
  reason: string
  /** The text that opens and closes the content. */
  summary: React.ReactNode
  /** The content that opens and closes. */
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

import { ChevronRightIcon } from '@radix-ui/react-icons'
import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import './DisclosureList.css'

export function DisclosureList({
  label,
  items,
}: {
  /** The name of the list for a screen reader. It isn't shown. */
  label: string
  /** The rows, in the order to show them. A row stays open while its `id` stays in the list. The whole row is the button, so put nothing to click in `cells`. Links go into `details`. */
  items: { id: string; cells: React.ReactNode[]; details: React.ReactNode }[]
}) {
  return (
    // Safari's screen reader forgets a list without markers unless the role says it.
    <ul className="disclosure-list" role="list" aria-label={label}>
      {items.map(({ id, cells, details }) => (
        <li key={id}>
          <details>
            <summary>
              <ChevronRightIcon aria-hidden />
              {cells.map((cell, index) => (
                <span key={index}><RecordText>{cell}</RecordText></span>
              ))}
            </summary>
            <div><RecordText>{details}</RecordText></div>
          </details>
        </li>
      ))}
    </ul>
  )
}

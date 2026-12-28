// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import React from 'react'
import { Time } from '../Time/Time'
import './PageHeader.css'

export function PageHeader({ title, action, asOf, children }: {
  /** The page's name, shown as its `h1`. */
  title: string
  /** One button at the right end of the title's row. */
  action?: React.ReactElement | undefined
  /** The time of the last answer, in ISO 8601 format. Without it, the line has only the page's words. */
  asOf?: string | undefined
  /** One line that says how things are. A screen reader announces it when it changes. */
  children: React.ReactNode
}) {
  return (
    <header className="page-header">
      <div className="page-header-row">
        <h1>{title}</h1>
        {action && <div className="page-header-action">{action}</div>}
      </div>
      <p>
        <span role="status">{children}</span>
        {asOf && <span className="muted"> · as of <Time iso={asOf} /></span>}
      </p>
    </header>
  )
}

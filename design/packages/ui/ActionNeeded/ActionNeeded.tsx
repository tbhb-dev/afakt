// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import React, { useId } from 'react'
import { CodeBlock } from '../CodeBlock/CodeBlock'
import { StateChip } from '../StateChip/StateChip'
import './ActionNeeded.css'

export function ActionNeeded({ title, state, command, children }: {
  /** What needs the person, shown as an `h2` that names the box. */
  title: string
  /** What it needs, in a few words. */
  state: string
  /** A command to copy. Without it, the link in the sentence is the next step. */
  command?: string | undefined
  /** One sentence that says what happened and what to do. It can have a link. */
  children: React.ReactNode
}) {
  const id = useId()
  return (
    <section className="action-needed" aria-labelledby={id}>
      <div className="action-needed-row">
        <h2 id={id}>{title}</h2>
        <StateChip state="Decision">{state}</StateChip>
      </div>
      <p>{children}</p>
      {command && <CodeBlock code={command} language="shellscript" />}
    </section>
  )
}

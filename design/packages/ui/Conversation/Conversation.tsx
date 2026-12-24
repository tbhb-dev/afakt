import { RecordText } from '../RecordText/RecordText'
import React, { useState } from 'react'
import { Button } from '../Button/Button'
export function Composer({
  value, onDraft, readOnly,
  send,
  busy = false,
  label = 'Message',
}: {
  /** The draft, for a caller that keeps it. Pass `onDraft` with it. */
  value?: string
  /** Runs with the new draft on each edit, and with an empty one after sending. */
  onDraft?: (text: string) => void
  /** Keeps the draft readable but stops editing and sending. */
  readOnly?: boolean
  /** Runs with the draft when a reader sends it. An empty draft isn't sent. */
  send: (text: string) => void
  /** Stops sending, for example while an answer is on its way. */
  busy?: boolean
  /** The visible label above the field. */
  label?: string
}) {
  const [local, update] = useState('')
  const draft = value ?? local
  const set = onDraft ?? update
  return (
    <form
      className="compose stack"
      onSubmit={(e) => {
        e.preventDefault()
        if (!readOnly && !busy && draft.trim()) {
          send(draft)
          set('')
        }
      }}
    >
      <label>
        {label}
        <span className="reticle">
          <textarea
            readOnly={readOnly}
            rows={2}
            value={draft}
            onChange={(e) => set(e.target.value)}
            onKeyDown={(e) => {
              if (
                e.key === 'Enter' &&
                !e.shiftKey &&
                !e.nativeEvent.isComposing &&
                e.keyCode !== 229
              ) {
                e.preventDefault()
                e.currentTarget.form?.requestSubmit()
              }
            }}
          />
        </span>
      </label>
      <div className="row">
        <Button primary disabled={readOnly || busy || !draft.trim()}>
          Send
        </Button>
        <small>Shift + Enter for a new line</small>
      </div>
    </form>
  )
}

export function Message({ speaker, children }: {
  /** Who wrote the message. */
  speaker: string
  /** The message's text. */
  children?: React.ReactNode
}) {
  return <p><strong>{speaker}</strong> · {React.Children.map(children, child => <RecordText>{child}</RecordText>)}</p>
}

export function ContactCard({ kind, id, title, children, inspect }: {
  /** The kind of record, such as `Run`. */
  kind: string
  /** The record's ID. */
  id: string
  /** The record's title. */
  title: string
  /** Details or actions to show before the Inspect evidence button. */
  children?: React.ReactNode
  /** Runs when a reader selects Inspect evidence, with the button, so that focus can return to it. */
  inspect: (source: HTMLElement) => void
}) {
  return <article className="cell rx-stack">
    <span className="signal">{kind} · <RecordText>{id}</RecordText></span>
    <strong><RecordText>{title}</RecordText></strong>
    <div className="row">
      {children}
      <Button aria-label={'Inspect evidence for ' + id} onClick={e => inspect(e.currentTarget)}>Inspect evidence</Button>
    </div>
  </article>
}

export function showLatest(stream: HTMLElement) {
  stream.scrollTop = stream.scrollHeight
  document.fonts.ready.then(() => {
    stream.scrollTop = stream.scrollHeight
  })
}

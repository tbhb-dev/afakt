import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Form as R } from 'radix-ui'
import './Form.css'
import '../Controls/Controls.css'

export function Form({
  label,
  initial,
  invalid,
  disabled,
  loading,
}: {
  /** The label of the title field. */
  label: string
  /** The title to start with. */
  initial?: string
  /** Marks the title as one that already exists. */
  invalid?: boolean
  /** Turns off the fields and the button. */
  disabled?: boolean
  /** Shows that the issue is saving, and turns off the fields and the button. */
  loading?: boolean
}) {
  return (
    <R.Root className="rx-form rx-stack" onSubmit={(e) => e.preventDefault()}>
      <R.Field className="rx-stack" name="title" serverInvalid={invalid}>
        <R.Label><RecordText>{label}</RecordText></R.Label>
        <span className="reticle">
          <R.Control
            required
            disabled={disabled || loading}
            defaultValue={initial}
            className="rx-input"
            aria-invalid={invalid}
          />
        </span>
        <R.Message match="valueMissing" className="rx-error">
          Enter an issue title.
        </R.Message>
        {invalid && (
          <R.Message forceMatch className="rx-error">
            This title already exists.
          </R.Message>
        )}
      </R.Field>
      <R.Field className="rx-stack" name="description">
        <R.Label>Description <span className="muted">Optional</span></R.Label>
        <span className="reticle"><R.Control className="rx-input" disabled={disabled || loading} /></span>
      </R.Field>
      <span className="reticle">
        <R.Submit
          className="rx-control"
          disabled={disabled || loading}
          aria-busy={loading}
        >
          {loading ? 'Saving…' : 'Save issue'}
        </R.Submit>
      </span>
    </R.Root>
  )
}

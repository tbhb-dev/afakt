# Task

An editor finishes a draft of an issue. Build the row of actions under the draft, as the default export of the file. It takes these props:

```tsx
type Props = {
  issue: { id: string; title: string; url: string }
  onSubmit: () => Promise<void>
  onCancel: () => void
}
```

The row holds four items, in this order:

1. The main action submits the draft. Its label includes the issue's ID. Until the promise settles, a person can't press the action again, and it says that it's submitting. It returns to normal whether the promise succeeds or fails.
2. The second action cancels.
3. The issue's ID comes next, and a person can copy it with one press.
4. A link to the issue ends the row. It looks like the other actions, and its text is the issue's title.

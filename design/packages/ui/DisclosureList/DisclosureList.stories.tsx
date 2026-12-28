import React from 'react'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { StateChip } from '../StateChip/StateChip'
import { DisclosureList } from './DisclosureList'

export default { tags: ['experimental'], title: 'Components/Disclosure list', component: DisclosureList }

type Items = React.ComponentProps<typeof DisclosureList>['items']
const profile = (id: string, provider: string, name: string, state: React.ReactNode = 'Not loaded yet') => ({
  id,
  cells: [provider, <strong>{name}</strong>, state],
  details: <p>Secret: <code>{id}</code></p>,
})
const profiles = [
  profile('claude-code-overnight', 'Claude Code', 'overnight'),
  profile('anthropic-api-trials', 'Anthropic API', 'trials'),
  profile('claude-code-work', 'Claude Code', 'work'),
  profile('claude-code-home', 'Claude Code', 'home'),
]
const list = (items: Items) => <DisclosureList label="LLM profiles" items={items} />
const summaries = (canvas: HTMLElement) => [...canvas.querySelectorAll('summary')]
const light = { mode: 'light' }
type Play = { canvasElement: HTMLElement }

export const Closed = {
  render: () => list(profiles),
  play: ({ canvasElement }: Play) => {
    // The second cells start at the same place after first cells of different lengths.
    const lefts = [...canvasElement.querySelectorAll('summary > span:nth-of-type(2)')]
      .map((cell) => cell.getBoundingClientRect().left)
    expect(lefts).toHaveLength(profiles.length)
    expect(new Set(lefts).size).toBe(1)
  },
}
export const ClosedLight = { ...Closed, globals: light }

export const Open = {
  render: () => list(profiles),
  play: async ({ canvasElement }: Play) => {
    await userEvent.click(summaries(canvasElement)[0]!)
    await expect(within(canvasElement).getByText('claude-code-overnight')).toBeVisible()
  },
}
export const OpenLight = { ...Open, globals: light }

export const OneRow = { render: () => list(profiles.slice(0, 1)) }
export const OneRowLight = { ...OneRow, globals: light }

export const LongTexts = {
  render: () => list([
    profile('claude-code-overnight', 'Claude Code, for the runs that start overnight and end before the morning', 'overnight-runs-of-the-whole-repository-with-every-check', <StateChip state="Unknown">Not loaded yet, because nothing has asked for this profile since the server started</StateChip>),
    profile('anthropic-api-trials', 'Anthropic API', 'trials'),
  ]),
  play: Open.play,
}
export const LongTextsLight = { ...LongTexts, globals: light }

function Refreshed() {
  const [items, setItems] = React.useState(profiles)
  return (
    <>
      <button type="button" onClick={() => setItems(items.toReversed())}>Refresh</button>
      {list(items)}
    </>
  )
}
export const StaysOpenAfterRefresh = {
  render: () => <Refreshed />,
  play: async ({ canvasElement }: Play) => {
    const [first, second] = summaries(canvasElement) as [HTMLElement, HTMLElement]
    await userEvent.click(first)
    await userEvent.tab()
    await expect(second).toHaveFocus()
    // The browser turns Enter on a summary into this click. userEvent doesn't.
    second.click()
    // A click from code leaves the focus on the row, as data that arrives by itself does.
    within(canvasElement).getByRole('button', { name: 'Refresh' }).click()
    await waitFor(() => expect(summaries(canvasElement)[3]).toBe(first))
    const open = summaries(canvasElement).filter((row) => row.parentElement!.hasAttribute('open'))
    await expect(open).toEqual([second, first])
    await expect(second).toHaveFocus()
  },
}

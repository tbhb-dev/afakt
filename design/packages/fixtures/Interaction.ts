import { userEvent } from 'storybook/test'

export function interaction(selector: string, state: 'hover' | 'focus') {
  return async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const control = canvasElement.querySelector<HTMLElement>(selector)!
    if (state === 'hover') {
      await userEvent.hover(control)
      control.dataset.previewHover = 'true'
    } else {
      await userEvent.tab()
      if (!control.matches(':focus')) control.focus()
    }
  }
}

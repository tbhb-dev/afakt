// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The one card of the page, for the uses that match.ts marked.

type Card = [name: string, short: string[], definition: string, others: [string, string][], note: string]

const cards: Record<string, Card> = Object.assign({}, ...[...document.querySelectorAll("script[data-term-cards]")]
  .map(script => JSON.parse(script.textContent!)))
if (Object.keys(cards).length) setup()

function element<K extends keyof HTMLElementTagNameMap>(tag: K, ...children: (Node | string)[]) {
  const node = document.createElement(tag)
  node.append(...children)
  return node
}
const link = (href: string, label: string) => Object.assign(element("a", label), { href })

function setup() {
  // The underline shows only where this script runs.
  document.documentElement.setAttribute("data-term-cards", "")
  const card = element("div")
  card.className = "term-card"
  card.popover = "auto"
  card.setAttribute("role", "dialog")
  const descriptions = element("div", ...Object.entries(cards).map(([slug, [, , definition]]) =>
    Object.assign(element("span", definition), { id: "term-definition-" + slug })))
  descriptions.hidden = true
  document.body.append(card, descriptions)

  for (const use of document.querySelectorAll<HTMLElement>("[data-term]:not([data-term-rest])")) {
    const span = use.tagName === "SPAN"
    if (span && !use.hasAttribute("data-term-first")) continue
    use.setAttribute("aria-describedby", "term-definition-" + use.dataset.term)
    if (!span) continue
    use.tabIndex = 0
    use.setAttribute("role", "button")
    use.setAttribute("aria-haspopup", "dialog")
    use.setAttribute("aria-expanded", "false")
  }

  let current: HTMLElement | undefined
  let opening: number | undefined, closing: number | undefined
  // Set while the focus returns to a word, so that this doesn't open its card again.
  let returning = false
  const useOf = (target: EventTarget | null) => target instanceof Element ? target.closest<HTMLElement>("[data-term]") : null
  // A name that runs through more than one element has a mark in each.
  const marks = (use: HTMLElement) => use.dataset.termAt
    ? document.querySelectorAll<HTMLElement>(`[data-term-at="${use.dataset.termAt}"][data-term="${use.dataset.term}"]`)
    : [use]

  function highlight(on: boolean) {
    if (!current) return
    for (const mark of marks(current)) mark.toggleAttribute("data-term-open", on)
    if (current.hasAttribute("aria-expanded")) current.setAttribute("aria-expanded", String(on))
  }

  function place() {
    if (!current) return
    const word = current.getBoundingClientRect(), edge = 8
    const { offsetWidth: width, offsetHeight: height } = card
    const left = Math.max(edge, Math.min(word.left, document.documentElement.clientWidth - width - edge))
    const above = word.bottom + height + edge > innerHeight && word.top > height + edge
    card.style.left = left + scrollX + "px"
    card.style.top = (above ? word.top - height - 4 : word.bottom + 4) + scrollY + "px"
  }

  function show(use: HTMLElement) {
    clearTimeout(opening)
    clearTimeout(closing)
    if (use === current && card.matches(":popover-open")) return
    highlight(false)
    current = use
    const slug = use.dataset.term!
    const [name, short, definition, others, note] = cards[slug]!
    card.setAttribute("aria-label", name)
    card.replaceChildren(element("p", element("strong", name), short.length ? ` (${short.join(", ")})` : ""),
      ...(note ? [element("p", note)] : []), element("p", definition),
      ...(others.length ? [element("p", "Not the same as: ",
        ...others.flatMap(([title, href], index) => [index ? ", " : "", link(href, title)]))] : []),
      element("p", link(`/knowledge/terms/${slug}/`, "Open the term")))
    if (!card.matches(":popover-open")) card.showPopover()
    highlight(true)
    place()
  }

  function hide() {
    clearTimeout(opening)
    if (card.matches(":popover-open")) card.hidePopover()
    highlight(false)
    current = undefined
  }

  // The browser also closes the card: Escape, a click elsewhere, or another popover.
  card.addEventListener("toggle", () => card.matches(":popover-open") || hide())
  addEventListener("resize", place)

  document.addEventListener("pointerover", event => {
    if (event.pointerType !== "mouse") return
    const use = useOf(event.target)
    if (use || card.contains(event.target as Node)) clearTimeout(closing)
    if (!use || use === current) return
    clearTimeout(opening)
    opening = window.setTimeout(() => show(use), 300)
  })
  document.addEventListener("pointerout", event => {
    if (event.pointerType !== "mouse") return
    const left = useOf(event.target) ?? (card.contains(event.target as Node) ? card : null)
    if (!left || left.contains(event.relatedTarget as Node | null)) return
    clearTimeout(opening)
    clearTimeout(closing)
    if (current && !card.contains(document.activeElement) && !current.matches(":focus-visible")) closing = window.setTimeout(hide, 200)
  })
  // A tap or a click opens the card. A link goes to its page, as before.
  document.addEventListener("click", event => {
    const use = useOf(event.target)
    if (use?.tagName === "SPAN" && getSelection()!.isCollapsed) show(use)
  })
  document.addEventListener("focusin", event => {
    const target = event.target as HTMLElement
    if (!returning && target.hasAttribute("data-term") && target.matches(":focus-visible")) show(target)
  })
  document.addEventListener("focusout", event => {
    const to = event.relatedTarget as Node | null
    if (current && to && to !== current && !card.contains(to)) hide()
  })
  // The card is at the end of the page, so Tab gets its links right after the word here.
  document.addEventListener("keydown", event => {
    const target = event.target as HTMLElement
    const links = card.querySelectorAll("a"), back = () => {
      returning = true
      current!.focus()
      returning = false
    }
    if ((event.key === "Enter" || event.key === " ") && target.matches("span[data-term]")) {
      event.preventDefault()
      show(target)
    } else if (!current || !card.matches(":popover-open")) {
      return
    } else if (event.key === "Escape") {
      event.preventDefault()
      if (card.contains(target)) back()
      hide()
    } else if (event.key !== "Tab") {
      return
    } else if (target === current && !event.shiftKey) {
      if (current.tagName === "SPAN") {
        event.preventDefault()
        links[0]!.focus()
      } else {
        hide()
      }
    } else if (event.shiftKey && target === links[0] && current.tabIndex >= 0) {
      event.preventDefault()
      back()
    } else if (!event.shiftKey && target === links[links.length - 1]) {
      // Back to the word, and the browser goes on from there.
      back()
      hide()
    }
  })
}

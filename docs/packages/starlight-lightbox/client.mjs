// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

const images = [...document.querySelectorAll(".sl-markdown-content img")].filter(image =>
  !image.closest("button, a:not([data-lightbox]), .no-lightbox")
)
if (images.length) setup()

function setup() {
  const dialog = document.createElement("dialog")
  dialog.className = "afakt-lightbox"
  dialog.setAttribute("aria-label", "Image viewer")
  dialog.innerHTML = `
    <header>
      <button autofocus>Close</button>
      <button>Previous</button>
      <button>Next</button>
      <button>Zoom out</button>
      <button>Reset</button>
      <button>Zoom in</button>
    </header>
    <div><img draggable="false" alt=""></div>
    <p aria-live="polite"></p>`
  document.body.append(dialog)
  const [close, previous, next, minus, reset, plus] = dialog.querySelectorAll("button")
  const stage = dialog.querySelector("div")
  const preview = dialog.querySelector("img")
  const caption = dialog.querySelector("p")
  const pointers = new Map()
  let index, scale, x, y

  // The width that shows the whole image, and the width at scale 1. The second is at least the
  // image's width on the page, so enlarging a tall image never makes it smaller.
  function widths() {
    const fit = Math.min(stage.clientWidth, stage.clientHeight * preview.naturalWidth / preview.naturalHeight)
    return { fit, full: Math.max(fit, images[index].getBoundingClientRect().width) }
  }

  function draw() {
    const { clientWidth: w, clientHeight: h } = stage
    const ratio = preview.naturalWidth / preview.naturalHeight
    // Until a new image has loaded, the ratio is still that of the one before it.
    if (!preview.complete || !ratio) return
    const { fit, full } = widths()
    scale = Math.max(fit / full, scale)
    const width = full * scale
    const height = width / ratio
    const limitX = Math.max(0, (width - w) / 2)
    const limitY = Math.max(0, (height - h) / 2)
    x = Math.max(-limitX, Math.min(limitX, x))
    y = Math.max(-limitY, Math.min(limitY, y))
    preview.style.width = width + "px"
    preview.style.transform = `translate(${(w - width) / 2 + x}px, ${(h - height) / 2 + y}px)`
  }

  function zoom(factor, cx = 0, cy = 0) {
    if (!preview.complete || !preview.naturalWidth) return
    const { fit, full } = widths()
    const value = Math.max(fit / full, Math.min(32, scale * factor))
    x = cx + (x - cx) * value / scale
    y = cy + (y - cy) * value / scale
    scale = value
    draw()
  }

  function show(i) {
    index = (i + images.length) % images.length
    const image = images[index]
    preview.alt = image.alt
    preview.src = image.currentSrc || image.src
    const label = image.closest("figure")?.querySelector("figcaption")?.textContent || image.alt
    caption.textContent = `${index + 1} of ${images.length} · ${label}`
    reset.click()
  }

  preview.onload = draw
  new ResizeObserver(draw).observe(stage)
  previous.hidden = next.hidden = images.length === 1
  previous.onclick = () => show(index - 1)
  next.onclick = () => show(index + 1)
  close.onclick = () => dialog.close()
  dialog.onclick = event => {
    if (event.target === dialog || event.target === stage) dialog.close()
  }
  reset.onclick = () => {
    scale = 1
    x = 0
    y = Infinity // The top of a tall image, once draw() limits it.
    draw()
  }
  plus.onclick = () => zoom(1.5)
  minus.onclick = () => zoom(1 / 1.5)
  dialog.onkeydown = event => {
    if (event.metaKey || event.ctrlKey || event.altKey) return
    switch (event.key) {
      case "+": case "=": plus.click(); break
      case "-": minus.click(); break
      case "0": reset.click(); break
      case "PageUp": previous.click(); break
      case "PageDown": next.click(); break
      case "ArrowLeft": x += 60; break
      case "ArrowRight": x -= 60; break
      case "ArrowUp": y += 60; break
      case "ArrowDown": y -= 60; break
      default: return
    }
    event.preventDefault()
    draw()
  }

  stage.onwheel = event => {
    event.preventDefault()
    const box = stage.getBoundingClientRect()
    zoom(Math.exp(-event.deltaY * 0.002), event.clientX - box.x - box.width / 2,
      event.clientY - box.y - box.height / 2)
  }
  preview.onpointerdown = event => {
    if (event.button !== 0 || pointers.size === 2) return
    preview.setPointerCapture(event.pointerId)
    pointers.set(event.pointerId, event)
  }
  preview.onlostpointercapture = event => pointers.delete(event.pointerId)
  preview.onpointermove = event => {
    const old = pointers.get(event.pointerId)
    if (!old) return
    pointers.set(event.pointerId, event)
    const other = [...pointers.values()].find(point => point !== event)
    if (other) {
      const distance = point => Math.hypot(point.clientX - other.clientX, point.clientY - other.clientY)
      if (distance(old)) zoom(distance(event) / distance(old))
    } else {
      x += event.clientX - old.clientX
      y += event.clientY - old.clientY
      draw()
    }
  }

  images.forEach((image, i) => {
    const button = image.closest("a[data-lightbox]") || image
    button.tabIndex = 0
    button.setAttribute("role", "button")
    button.setAttribute("aria-haspopup", "dialog")
    button.setAttribute("aria-label", "Enlarge " + (image.alt || "image"))
    button.onclick = event => {
      if (event.metaKey || event.ctrlKey || event.shiftKey) return
      event.preventDefault()
      // On closing, the browser gives the focus back to the element that has it now. Safari doesn't focus a clicked link.
      button.focus()
      dialog.dataset.mode = document.documentElement.dataset.theme
      dialog.showModal()
      show(i)
    }
    button.onkeydown = event => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault()
        button.click()
      }
    }
  })
}

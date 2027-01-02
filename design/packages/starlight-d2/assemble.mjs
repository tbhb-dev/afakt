// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Makes one picture of a diagram's four images, in a page's parsed HTML.
export function assemble(parent) {
  for (const node of parent.childNodes) {
    if (!node.childNodes) continue
    if (node.tagName !== "span" || !node.attrs.some(attr => attr.name === "data-d2")) {
      assemble(node)
      continue
    }
    const images = node.childNodes.filter(child => child.tagName === "img")
    const urls = images.map(image => image.attrs.find(attr => attr.name === "src").value)
    if (urls.length !== 4) throw new Error("Expected four D2 assets")
    const [light, png, dark, night] = urls
    const source = images[0]
    source.nodeName = source.tagName = "source"
    source.attrs = [
      { name: "type", value: "image/svg+xml" },
      { name: "srcset", value: light },
      { name: "data-light", value: light },
      { name: "data-dark", value: dark },
    ]
    images[1].attrs.push({ name: "data-light", value: png }, { name: "data-dark", value: night })
    node.nodeName = node.tagName = "picture"
    node.childNodes = [source, images[1]]
  }
}

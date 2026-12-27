// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Only the preview imports lit, so Vite finds it before the run only by
// scanning the preview. Found during the run, it reloads the page and no
// story runs.
import { html, LitElement } from "lit";

customElements.define(
  "smoke-notice",
  class extends LitElement {
    override render() {
      return html`<p>Hello from the preview</p>`;
    }
  },
);

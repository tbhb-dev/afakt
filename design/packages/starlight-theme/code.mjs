// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import light from "@afakt/tokens/extension/light.json" with { type: "json" }
import dark from "@afakt/tokens/extension/dark.json" with { type: "json" }

const frame = "var(--afakt-docs-code-frame-bg)"
const border = "var(--afakt-docs-code-frame-border)"
const block = "var(--afakt-docs-code-block-bg)"
const ink = "var(--afakt-docs-code-gutter-fg)"
const mark = "var(--afakt-docs-code-mark-border)"

export default {
  themes: [dark, light],
  shiki: { langAlias: { starlark: "python" } },
  minSyntaxHighlightingColorContrast: 0,
  styleOverrides: {
    codeBackground: block,
    codeFontFamily: "var(--sl-font-mono)",
    codeFontSize: "var(--sl-text-code)",
    // Panel corners, as on the example frames, and flat surfaces without shadows.
    // Expressive Code draws the border at this radius plus the border width.
    borderWidth: "var(--afakt-stroke-rule-width)",
    borderRadius: "calc(var(--afakt-shape-panel-corner) - var(--afakt-stroke-rule-width))",
    borderColor: border,
    gutterBorderColor: border,
    gutterForeground: ink,
    gutterHighlightForeground: ink,
    focusBorder: mark,
    scrollbarThumbColor: border,
    scrollbarThumbHoverColor: ink,
    frames: {
      frameBoxShadowCssValue: "none",
      editorBackground: block,
      editorTabBarBackground: frame,
      editorTabBarBorderColor: border,
      editorTabBarBorderBottomColor: border,
      editorActiveTabBackground: block,
      editorActiveTabForeground: ink,
      editorActiveTabBorderColor: border,
      editorActiveTabIndicatorTopColor: mark,
      editorActiveTabIndicatorBottomColor: block,
      terminalBackground: block,
      terminalTitlebarBackground: frame,
      terminalTitlebarBorderBottomColor: border,
      terminalTitlebarDotsForeground: ink,
      terminalTitlebarForeground: ink,
      inlineButtonBackground: frame,
      inlineButtonForeground: ink,
      inlineButtonBorder: border,
      tooltipSuccessBackground: "var(--afakt-docs-code-ins-bg)",
      tooltipSuccessForeground: "var(--afakt-docs-code-ins-fg)",
    },
    textMarkers: {
      lineMarkerLabelColor: ink,
      markBackground: "var(--afakt-docs-code-mark-bg)",
      markBorderColor: mark,
      insBackground: "var(--afakt-docs-code-ins-bg)",
      insBorderColor: "var(--afakt-docs-code-ins-emphasis)",
      insDiffIndicatorColor: "var(--afakt-docs-code-ins-fg)",
      delBackground: "var(--afakt-docs-code-del-bg)",
      delBorderColor: "var(--afakt-docs-code-del-emphasis)",
      delDiffIndicatorColor: "var(--afakt-docs-code-del-fg)",
    },
  },
}

// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The styles that every page of components needs, in cascade order. They're
// module imports, so a component that imports one of them again doesn't move it.
// The tokens and their fonts come with them, because the base styles name both.
import '@afakt/tokens'
import './Base/Base.css'
import './Disabled/Disabled.css'
import './Designed/Designed.css'
import './Controls/Controls.css'

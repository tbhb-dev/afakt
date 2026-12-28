# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""The transition of the rules that check Go code for a platform of choice."""

# Internal: consumers load //:defs.bzl.
visibility(["//", "//private/...", "//tests/..."])

_PLATFORMS = "//command_line_option:platforms"

# Without a `platform` on the rule, the configuration stays as it is.
platform_transition = transition(
    implementation = lambda settings, attr: {_PLATFORMS: str(attr.platform) if attr.platform else settings[_PLATFORMS]},
    inputs = [_PLATFORMS],
    outputs = [_PLATFORMS],
)

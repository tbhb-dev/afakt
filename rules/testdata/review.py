# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
"""Run the policy subcommand without importing unrelated CLI commands."""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
from tbhbdev.review.review_policy import main

if sys.argv[1:3] != ["review", "policy"]:
    raise SystemExit("expected review policy")
raise SystemExit(main(sys.argv[3:], "review policy"))

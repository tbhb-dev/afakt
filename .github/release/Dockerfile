# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
ARG TARGETARCH
COPY --chmod=755 afakt-linux_${TARGETARCH} /afakt
ENTRYPOINT ["/afakt", "server"]

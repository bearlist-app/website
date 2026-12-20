FROM --platform=$BUILDPLATFORM docker.m.daocloud.io/library/alpine:latest AS base
RUN test -s /etc/ssl/certs/ca-certificates.crt && mkdir /site-data && chown 65532:65532 /site-data
FROM scratch
ARG TARGETARCH
COPY --from=base /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=base --chown=65532:65532 /site-data /data
COPY --chmod=755 bin/site-${TARGETARCH} /site
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/site"]

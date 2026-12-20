# This stage only supplies the CA bundle and an empty data directory.
ARG CERT_IMAGE=swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/alpine:latest@sha256:33735bd63cf84d7e388d9f6d297d348c523c044410f553bd878c6d7829612735
FROM --platform=$BUILDPLATFORM ${CERT_IMAGE} AS base
RUN test -s /etc/ssl/certs/ca-certificates.crt && mkdir /site-data && chown 65532:65532 /site-data
FROM scratch
ARG TARGETARCH
COPY --from=base /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=base --chown=65532:65532 /site-data /data
COPY --chmod=755 bin/site-${TARGETARCH} /site
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/site"]

# syntax=docker/dockerfile:1.12
# TLS entry: Nginx owns TLS termination and explicit route dispatch. It is a
# separate image from Next. Certificates and keys are mounted at runtime only.
FROM nginxinc/nginx-unprivileged:1.30.6-alpine3.24@sha256:f5116ed4606f3eb015dd4a8e28cb9b351476dc0ad4bc6e9f93b19cec130cdf03
# Alpine packages take the security fixes published after the base image was
# built (RDV2-WS-P07-A25, ADR-0015 A3); the image runs as its unprivileged
# user again afterwards.
USER root
RUN apk upgrade --no-cache
USER 101
COPY platform/entry/nginx.conf /etc/nginx/nginx.conf
EXPOSE 8443

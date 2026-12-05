# syntax=docker/dockerfile:1.12
# TLS entry: Nginx owns TLS termination and explicit route dispatch. It is a
# separate image from Next. Certificates and keys are mounted at runtime only.
FROM nginxinc/nginx-unprivileged:1.30.3-alpine3.23@sha256:b3f2436575bd5be7386518084d842dac414ab4962712afa31e99e0942a56e3b2
COPY platform/entry/nginx.conf /etc/nginx/nginx.conf
EXPOSE 8443

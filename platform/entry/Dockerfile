# syntax=docker/dockerfile:1.12
# TLS entry: Nginx owns TLS termination and explicit route dispatch. It is a
# separate image from Next. Certificates and keys are mounted at runtime only.
#
# The base is the official Nginx stable image: the unprivileged variant had not
# published Nginx 1.30.7, which fixes the Critical findings of 1.30.6
# (RDV2-WS-P07-A25, ADR-0015 A3). Alpine packages take the security fixes
# published after the base image was built, the unused default site goes, and
# the image runs as the unprivileged `nginx` user (uid 101); nginx.conf keeps
# its pid and temporary files under /tmp and declares no `user` directive.
FROM nginx:1.30.8-alpine3.24@sha256:8eb04fe3b385090e9aa02961f77398ad09b6bf33ab07f6669a5bb7acce22c0d3
RUN apk upgrade --no-cache && rm -f /etc/nginx/conf.d/default.conf
COPY platform/entry/nginx.conf /etc/nginx/nginx.conf
COPY platform/entry/rdv2-upstreams.conf /etc/nginx/rdv2-upstreams.conf
USER 101:101
EXPOSE 8443

# Only versions.yaml builds this stage. It adds the lookup of deployed versions.
FROM python:3.13-alpine3.23@sha256:bf88c40985006a79ca25458159a4da1dffc457f9ae234e948b2d6df56ca5ebd2 AS versions
COPY --chmod=0755 adapters /opt/charlotte/adapters
RUN pip install --no-cache-dir --no-compile --only-binary=:all: --require-hashes -r /opt/charlotte/adapters/requirements.txt \
    && cd /opt/charlotte/adapters && python3 -c "import knowledge" && find . -name __pycache__ -prune -exec rm -r {} +
COPY --chmod=0755 charlotte /usr/local/bin/charlotte
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/charlotte"]
CMD ["all"]

FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
COPY --chmod=0755 charlotte /usr/local/bin/charlotte
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/charlotte"]
CMD ["all"]

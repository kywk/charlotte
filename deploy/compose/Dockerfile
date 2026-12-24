FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
COPY --chmod=0755 charlotte /usr/local/bin/charlotte
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/charlotte"]
CMD ["all"]

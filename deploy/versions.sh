# Every image is pinned by digest because tags move. deploy/release.sh checks
# that deploy/compose uses the same values.
# PostgreSQL 16 with pgvector.
POSTGRES_IMAGE=pgvector/pgvector:pg16@sha256:e6d8e5e37ceb25639628e11ca011b90ff6f2b7beb9c2698b2575f3b0038a4c30
FLYWAY_IMAGE=flyway/flyway:13.13.0@sha256:53b3979ee3928ffab3019aadac89704dc939d54489e02dc3a600d86a4afb110c
RUNTIME_IMAGE=alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
PYTHON_IMAGE=python:3.13-alpine3.23@sha256:bf88c40985006a79ca25458159a4da1dffc457f9ae234e948b2d6df56ca5ebd2
CLAMAV_IMAGE=clamav/clamav-debian:1.5@sha256:cae7b04f62d66416f2355847b4b300df1d6c18244a15cc6ec1733665eafac9a4
# The knowledge base client in the package. Its project is now called Raggle.
DOGSTACK_COMMIT=d993fcd74ec1c999e6bd8c833fbe5564a9d77b72

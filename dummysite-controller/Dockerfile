# Build the manager binary
FROM golang:1.22 AS builder

WORKDIR /workspace

# Copy Go module files
COPY go.mod go.mod

# Cache dependencies
RUN go mod download

# Copy the source code
COPY ./api ./api
COPY ./cmd ./cmd
COPY ./internal ./internal

# Resolve all dependencies and generate go.sum
RUN go mod tidy

# Build
RUN CGO_ENABLED=0 GOOS=linux go build -a -o manager ./cmd/main.go

# Use distroless as minimal base image
FROM gcr.io/distroless/static:nonroot

WORKDIR /
COPY --from=builder /workspace/manager .

USER 65532:65532

ENTRYPOINT ["/manager"]

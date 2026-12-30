FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod .
COPY scan40 ./scan40
COPY cmd ./cmd
RUN go test ./... && CGO_ENABLED=0 go build -trimpath -o /msl-scan ./cmd/scan40
FROM scratch
COPY --from=builder /msl-scan /msl-scan
USER 65532:65532
ENTRYPOINT ["/msl-scan"]

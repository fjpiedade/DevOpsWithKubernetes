FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY main.go .
RUN CGO_ENABLED=0 go build -o /log-reader main.go

FROM scratch
COPY --from=builder /log-reader /log-reader
ENTRYPOINT ["/log-reader"]

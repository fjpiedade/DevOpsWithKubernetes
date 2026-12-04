FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./

RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=linux go build -p 2 -o todo-backend .

FROM alpine:3.22

WORKDIR /app

COPY --from=builder /app/todo-backend .

CMD ["./todo-backend"]

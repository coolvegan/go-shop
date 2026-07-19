FROM golang:alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /app/agent-server .

FROM scratch
COPY --from=builder /app/agent-server /agent-server
EXPOSE 3334
ENTRYPOINT ["/agent-server"]

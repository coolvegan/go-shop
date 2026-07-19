FROM golang:1.26.5 AS builder

WORKDIR /app
COPY mcp-server/go.mod mcp-server/go.sum ./
# RUN pwd
# RUN ls -la
RUN go mod download
COPY mcp-server/ .
# RUN pwd
# RUN ls -la
RUN CGO_ENABLED=0 go build -o /app/mcp-server .

FROM scratch
COPY --from=builder /app/mcp-server /mcp-server
COPY schema.sql /schema.sql
COPY seed.sql /seed.sql

EXPOSE 3335
ENTRYPOINT ["/mcp-server"]


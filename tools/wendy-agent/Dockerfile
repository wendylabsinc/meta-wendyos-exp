FROM alpine:3.20 AS builder
RUN apk add --no-cache go git
ENV GOPATH=/go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /out/wendy-agent ./...

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=builder /out/wendy-agent /usr/local/bin/wendy-agent
ENTRYPOINT ["/usr/local/bin/wendy-agent"]

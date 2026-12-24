# Stage 1: Build the Go binary
FROM golang:1.21-alpine AS builder

WORKDIR /build

# Copy the go directory from your project root into the container
COPY go/ .

# Build the binary with size optimizations (strip debug info)
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -trimpath -o au_bot .

# Stage 2: Create the final lightweight image
FROM alpine:latest

WORKDIR /app

# Copy the binary from the builder stage
COPY --from=builder /build/au_bot .

# Install CA certificates for HTTPS requests
RUN apk --no-cache add ca-certificates

# Run the binary
CMD ["./au_bot"]

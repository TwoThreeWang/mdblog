# Build Stage
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Install build dependencies
RUN apk add --no-cache git

# Copy go mod and sum files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -o mdblog main.go

# Run Stage
FROM alpine:latest

WORKDIR /app

# Install runtime dependencies if needed
RUN apk add --no-cache ca-certificates tzdata

# Copy binary from builder
COPY --from=builder /app/mdblog .

# Copy static resources and templates
COPY --from=builder /app/themes ./themes
COPY --from=builder /app/admin ./admin
COPY --from=builder /app/config.yaml ./config.yaml.default

# Create content directory
RUN mkdir -p content

# Expose port
EXPOSE 8080

# Environment variables with default values
ENV PORT=8080
ENV GIN_MODE=release

# Run the application
CMD ["./mdblog"]

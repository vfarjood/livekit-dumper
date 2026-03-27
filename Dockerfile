# Stage 1: Build the application
FROM golang:1.23 AS builder

# Set working directory
WORKDIR /app

# Copy go.mod and go.sum to download dependencies
COPY go.mod go.sum ./
RUN go mod tidy

# Copy the entire project source code
COPY . .

# Build the application with debugging symbols
RUN go build -o rtcdumper ./cmd/server

# Stage 2: Create a lightweight runtime image
FROM debian:bookworm-slim

# Install ca-certificates and basic tools for debugging
RUN apt-get update && apt-get install -y ca-certificates curl && rm -rf /var/lib/apt/lists/*

# Set working directory
WORKDIR /app

# Copy the compiled binary from the builder stage
COPY --from=builder /app/rtcdumper .

# Ensure the binary is executable
RUN chmod +x /app/rtcdumper

# Copy the config.yaml file
COPY config.yaml .

# Expose the HTTP port from config.yaml
EXPOSE 8090

# Healthcheck to verify the app is running
HEALTHCHECK --interval=30s --timeout=3s \
    CMD curl -f http://localhost:8090/ || exit 1

# Command to run the application with config file explicitly specified
CMD ["./rtcdumper", "--config", "/app/config.yaml"]
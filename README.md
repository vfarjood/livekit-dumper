## Project Overview

**livekit-dumper** captures raw RTP/RTCP streams from LiveKit sessions and saves them to a custom binary format. These dump files can be processed later by a recording service (e.g., Composer) to produce synchronized media files (MP4, etc.).

### Key Features

- 🚀 **HTTP Server Mode**: Dynamically start/stop recordings via REST API
- 🔒 **Thread-Safe Writes**: Ensures data integrity across multiple tracks
- 🌐 **LiveKit Integration**: Acts as a hidden participant in WebRTC rooms

---

### HTTP Server Mode

The application runs an HTTP server (configured via a YAML file) that listens on a specified address and port. External clients can send HTTP requests to dynamically start or stop recording sessions.

---

### Flow Architecture

The livekit-dumper captures WebRTC streams from a LiveKit Server via a WebRTC PeerConnection, managed by the RoomManager.
The HTTPHandler processes Webhooks from LiveKit for event-driven control (e.g., room and participant events) and handles API requests.
The Track component subscribes to the available tracks in the LiveKit room and receives stream data.
The Writer then dumps the packets into local files (e.g., \*.dump).
After the room has no active tracks, the RoomManager disconnects from the room, and the S3Uploader uploads the recorded files to an AWS S3 Bucket.

```mermaid

flowchart TD
    subgraph livekit-dumper
        C[RoomManager]
        D[HTTPHandler]
        E[Track]
        F[Writer]
        G[S3Uploader]
        C -->|<4>Subscribe to Tracks| E
        E -->|<5>Receive Streams| F
        F -->|<6>Dump Packets| G
        D -->|<2>Room_Started| C
    end
    A["LiveKit Server<br>(WebRTC Platform)"] <-->|<3>WebRTC PeerConnection| C
    A -->|<1> Webhook Events| D
    G -->|<7>File Upload| H["AWS S3 Bucket<br>(Stored Media Files)"]
```

---

### Directory Structure

Below is the project's directory layout:

```sh
livekit-dumper/
├── go.mod
├── config.yaml
├── cmd/
│   └── main.go             # Main entry point: CLI and HTTP server
├── ci/
│   └── *.yml               # All the CI/CD environment yaml files
├── internal/
│   ├── cloud/
│   │   └── s3uploader.go   # S3 uploader implementation
│   ├── config/
│   │   └── config.go       # Configuration handling
│   ├── logger/
│   │   └── logger.go       # Logger implementation
│   ├── handler/
│   │   └── handler.go      # Webhook and http handler
│   ├── file/
│   │   └── writer.go       # Dump file writer implementation
│   ├── room/
│   │   ├── manager.go      # Room management interface
│   │   ├── room.go         # LiveKit Room implementation
│   │   ├── participant.go  # Participant manages tracks
│   ├── track/
│   │   ├── audiotrack.go   # Audio track handler for audio-only mode
│   │   ├── rtptrack.go     # rtp track handles all the rtp/rtcp packets
│   │   ├── track.go        # Track is Base class
│   ├── rtc/
│   │   └── rtpreceiver.go # RTP processing
│   ├── server/
│   │   └── server.go       # HTTP server implementation
```

---

### livekit-dumper Architecture

The architecture of `livekit-dumper` is organized into modular layers, each encapsulated within its own package under `internal`.

#### **Configuration Layer (`internal/config`)**

Manages application settings loaded from a YAML file and overridden by command-line flags. It includes configurations for:

- HTTP server
- LiveKit connection
- Logging
- Output storage (local or S3)

#### **Room Management Layer (`internal/room`)**

Handles:

- Connections to WebRTC rooms (currently LiveKit)
- Participant management

Uses interfaces for flexibility and supports dynamic room operations via HTTP requests.

#### **Track Management Layer (`internal/track`)**

Handles:

- Track subscriptions

Uses interfaces for flexibility and supports dynamic room operations via HTTP requests.

#### **File Writing Layer (`internal/file`)**

Responsible for:

- Writing RTP/RTCP packets and metadata to dump files in a custom binary format
- Ensuring thread-safe operations

#### **RTC Processing Layer (`internal/rtc`)**

Processes incoming RTP packets by:

- Handling reordering and depacketization
- Using a sample builder tailored to each track's codec

#### **Cloud Uploading Layer (`internal/cloud`)**

Manages:

- Uploading dump files to an AWS S3 bucket (if configured)
- Performing reachability checks
- Handling errors in detail

#### **HTTP Server Layer (`internal/server`)**

works as Webhook event endpoints and also listens to direct http request:

- `room_started` -- start recording the session
- `room_finished` -- end recording for that session
- `/start` -- Starts a recording session
- `/stop` -- Stops a recording session

Leverages Handler to provide RESTful endpoints to control recording sessions.

---

### Usage Instructions

#### **Building the Project**

First, you need to compile and build the project, which will create an executable application. Make sure you have Golang installed on your machine. Then, build the project using the following command:

```sh
go build -o livekit-dumper ./cmd/server/main.go
```

This will produce an executable application named livekit-dumper.

---

#### **Creating a Configuration File**

Create a `config.yaml` file with the following contents:

```yaml
# livekit-dumper config:
http:
  address: "0.0.0.0"
  port: 8090

livekit:
  host: "http://localhost:7880"
  api_key: "devkey"
  api_secret: "secret"

logging:
  mode: "development" # Options: development, production
  level: "info" # Options: debug, info, warn, error
  format: "compact" # Options: "compact" or "verbose"

output:
  mode: "rtp" # Options: "rtp", "audio", "video"
  path: "output" # directory to save dump files
  s3:
    enable: true
    access_key: "s3-access-key"
    secret_key: "s3-secret-key"
    bucket: "s3-bucket"
    region: "s3-region"

webhook:
  enable: true # enable Webhook
  automatic_recording: true # If enabled, records all rooms based on webhook events
```

- The HTTP section defines the server's `address` and `port`.
- The LiveKit section contains API credentials and the LiveKit host.
- The Logging section allows setting the log level and mode.
- The Output section configures local storage or S3 as the dump file destination.

---

## Environment Variables

Configure `livekit-dumper` using these environment variables, which override `config.yaml` and CLI flags. Set them in a `.env` file, Docker Compose, Kubernetes, or CI/CD pipelines.

### HTTP Configuration

- **`HTTP_ADDRESS`**: HTTP server address (default: `0.0.0.0`).
- **`HTTP_PORT`**: HTTP server port (default: `8090`).

### LiveKit Server Configuration

- **`LIVEKIT_ENABLE`**: Enable LiveKit integration (`true`/`false`, default: `true`).
- **`LIVEKIT_HOST`**: LiveKit server URL (e.g., `wss://your-livekit-server`, required).
- **`LIVEKIT_API_KEY`**: LiveKit API key (required, secure).
- **`LIVEKIT_API_SECRET`**: LiveKit API secret (required, secure).

### Room Configuration

- **`ROOM_TRACK_SUBSCRIPTION_TIMEOUT`**: Wait time for track subscription (ms, default: `2000`).
- **`ROOM_INACTIVE_DISCONNECT_DELAY`**: Delay before disconnecting inactive room (ms, default: `1000`).
- **`ROOM_DISCONNECT_TIMEOUT`**: Max wait for room disconnection (ms, default: `2000`).

### Logging Configuration

- **`LOGGING_MODE`**: Logging mode (`development`/`production`, default: `development`).
- **`LOGGING_LEVEL`**: Log level (`debug`/`info`/`warn`/`error`, default: `info`).
- **`LOGGING_FORMAT`**: Log format (`compact`/`verbose`, default: `compact`).

### Output Configuration

- **`OUTPUT_MODE`**: Output type (`rtp`/`audio`/`video`, default: `rtp`).
- **`OUTPUT_PATH`**: Directory for dump files (default: `output`).

### S3 Configuration

- **`S3_ENABLE`**: Enable S3 storage (`true`/`false`, default: `true`).
- **`S3_ACCESS_KEY`**: AWS S3 access key (required if enabled, secure).
- **`S3_SECRET_KEY`**: AWS S3 secret key (required if enabled, secure).
- **`S3_BUCKET`**: S3 bucket name (required if enabled).
- **`S3_REGION`**: S3 bucket region (e.g., `us-east-1`, required if enabled).

### Webhook Configuration

- **`WEBHOOK_ENABLE`**: Enable webhooks (`true`/`false`, default: `true`).
- **`WEBHOOK_AUTOMATIC_RECORDING`**: Auto-record rooms via webhooks (`true`/`false`, default: `true`).

### RabbitMQ Configuration

- **`RABBITMQ_ENABLE`**: Enable RabbitMQ integration (`true`/`false`, default: `true`).
- **`RABBITMQ_URL`**: RabbitMQ connection URL (alternative to individual connection parameters).
- **`RABBITMQ_HOST`**: RabbitMQ server host (default: `localhost`).
- **`RABBITMQ_PORT`**: RabbitMQ server port (default: `5672`).
- **`RABBITMQ_USERNAME`**: RabbitMQ username (required if enabled).
- **`RABBITMQ_PASSWORD`**: RabbitMQ password (required if enabled).
- **`RABBITMQ_VHOST`**: RabbitMQ virtual host (default: `/`).
- **`RABBITMQ_EXCHANGE`**: RabbitMQ exchange name (required if enabled).
- **`RABBITMQ_QUEUE_NAME`**: RabbitMQ queue name (required if enabled).
- **`RABBITMQ_ROUTING_KEY`**: RabbitMQ routing key (required if enabled).

## Example `.env`

```env
HTTP_ADDRESS=0.0.0.0
HTTP_PORT=8090
LIVEKIT_ENABLE=true
LIVEKIT_HOST=wss://your-livekit-server
LIVEKIT_API_KEY=your-api-key
LIVEKIT_API_SECRET=your-api-secret
ROOM_TRACK_SUBSCRIPTION_TIMEOUT=2000
ROOM_INACTIVE_DISCONNECT_DELAY=1000
ROOM_DISCONNECT_TIMEOUT=2000
LOGGING_MODE=development
LOGGING_LEVEL=info
LOGGING_FORMAT=compact
OUTPUT_MODE=rtp
OUTPUT_PATH=output
S3_ENABLE=true
S3_ACCESS_KEY=your-access-key
S3_SECRET_KEY=your-secret-key
S3_BUCKET=your-bucket
S3_REGION=your-region
WEBHOOK_ENABLE=true
WEBHOOK_AUTOMATIC_RECORDING=true
RABBITMQ_ENABLE=true
RABBITMQ_HOST=localhost
RABBITMQ_PORT=5672
RABBITMQ_USERNAME=guest
RABBITMQ_PASSWORD=guest
RABBITMQ_VHOST=licode
RABBITMQ_EXCHANGE=recordingExchange
RABBITMQ_QUEUE_NAME=livekit-dumper-recordings
RABBITMQ_ROUTING_KEY=livekit-dumper-recordings-routingkey
```

#### **Running the Application**

##### **- Run in Docker**

build:

```sh
docker build -t rtcdumper:latest .
```

run with config.yml config file:

```sh
 docker run -it -p 8090:8090 rtcdumper:latest
```

run with custom environment variable:

```sh
docker run -it --rm \
  -p 8090:8090 \
  -e HTTP_ADDRESS=0.0.0.0 \
  -e HTTP_PORT=8090 \
  -e LIVEKIT_ENABLE=true \
  -e LIVEKIT_HOST=ws://localhost:7880 \
  -e LIVEKIT_API_KEY=devkey \
  -e LIVEKIT_API_SECRET=secret \
  -e S3_ACCESS_ENABLE=true \
  -e S3_ACCESS_KEY="s3-key" \
  -e S3_SECRET_KEY="s3-secret" \
  -e S3_BUCKET="s3-bucket" \
  -e S3_REGION="s3-region" \
  -e RABBITMQ_ENABLE=true \
  -e RABBITMQ_HOST=localhost \
  -e RABBITMQ_PORT=5672 \
  -e RABBITMQ_USERNAME=guest \
  -e RABBITMQ_PASSWORD=guest \
  -e RABBITMQ_VHOST=licode \
  -e RABBITMQ_EXCHANGE=recordingExchange \
  -e RABBITMQ_QUEUE_NAME=livekit-dumper-recordings \
  -e RABBITMQ_ROUTING_KEY=livekit-dumper-recordings-routingkey \
  rtcdumper:latest

```

##### **- Run locally**

##### **- Run in Docker**

build:

```sh
docker build -t rtcdumper:latest .
```

run with config.yml config file:

```sh
 docker run -it -p 8090:8090 rtcdumper:latest
```

run with custom environment variable:

```sh
docker run -it --rm \
  -p 8090:8090 \
  -e HTTP_ADDRESS=0.0.0.0 \
  -e HTTP_PORT=8090 \
  -e LIVEKIT_ENABLE=true \
  -e LIVEKIT_HOST=ws://localhost:7880 \
  -e LIVEKIT_API_KEY=devkey \
  -e LIVEKIT_API_SECRET=secret \
  -e S3_ACCESS_ENABLE=true \
  -e S3_ACCESS_KEY="s3-key" \
  -e S3_SECRET_KEY="s3-secret" \
  -e S3_BUCKET="s3-bucket" \
  -e S3_REGION="s3-region" \
  -e RABBITMQ_ENABLE=true \
  -e RABBITMQ_HOST=localhost \
  -e RABBITMQ_PORT=5672 \
  -e RABBITMQ_USERNAME=guest \
  -e RABBITMQ_PASSWORD=guest \
  -e RABBITMQ_VHOST=licode \
  -e RABBITMQ_EXCHANGE=recordingExchange \
  -e RABBITMQ_QUEUE_NAME=livekit-dumper-recordings \
  -e RABBITMQ_ROUTING_KEY=livekit-dumper-recordings-routingkey \
  rtcdumper:latest

```

##### **- Run locally**

#### **Starting the Application**

Run the application with the configuration file:

```sh
./livekit-dumper --config config.yaml
```

- The application loads the YAML configuration.
- An HTTP server starts and listens on 0.0.0.0:8090.

---

#### **Automatic-Recording based on Webhook event**

When you enable the webhook, the livekit-dumper acts as a webhook endpoint for the LiveKit server. The server sends all webhook events to the livekit-dumper. Two important events are `room_started` and `room_finished`. Upon receiving these events, the livekit-dumper will start or stop recording for the corresponding room specified in the webhook payload.

---

#### **Starting a Recording Session**

Send an HTTP request to start a recording session (e.g., using `curl`):

```sh
curl "http://localhost:8090/start?roomName=webrtc&identity=dumper"
```

- This connects to the LiveKit room named webrtc as the participant dumper.
- For each subscribed track, a corresponding .dump file (e.g., dumper-<trackID>.dump) is created.

---

#### **Stopping a Recording Session**

To stop the recording session, send:

```sh
curl "http://localhost:8090/stop?roomName=webrtc"
```

- This disconnects the participant from the room.
- The RTP/RTCP read loops exit, finalizing the dump file.

---

#### **Additional Notes**

- S3 Integration: Enable by setting `mode: "rtp" # Options: "rtp", "audio"` config.
- Dump File Format: Includes headers for packet type, direction, and timestamp, ensuring compatibility with downstream processing tools.
- By default, the final dump file will be saved in the `output` directory at the root of the project, with the `roomName` as a subdirectory.

---

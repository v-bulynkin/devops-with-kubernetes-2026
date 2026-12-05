# Stage 1: Build stage
FROM python:3.12-alpine AS builder

WORKDIR /build

COPY requirements.txt .
RUN pip install --user --no-cache-dir -r requirements.txt

# Stage 2: Final runtime stage
FROM python:3.12-alpine

WORKDIR /app

COPY --from=builder /root/.local /root/.local
COPY . .

ENV PATH=/root/.local/bin:$PATH

# Disable Werkzeug file watcher (avoids fsnotify errors in containers)
ENV WERKZEUG_RUN_MAIN=true

# Defaults - override via ConfigMap / env
ENV NATS_URL=nats://nats-svc:4222
ENV NATS_SUBJECT=todo.events
ENV NATS_QUEUE=broadcaster-queue
ENV EXTERNAL_SERVICE_URL=""
ENV EXTERNAL_SERVICE_TIMEOUT=5
ENV HEALTH_CHECK_INTERVAL=30
ENV BROADCASTER_PORT=5000

EXPOSE 5000

CMD ["python", "app.py"]

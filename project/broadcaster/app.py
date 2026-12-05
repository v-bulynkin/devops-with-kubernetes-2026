"""
Broadcaster service — receives todo events from NATS and forwards them
to an external notification service (generic HTTP POST).

Scaling: uses NATS queue groups so that each message is delivered to
exactly one replica.  Duplicate delivery is impossible; occasional
message loss is acceptable per requirements.
"""

import os
import sys
import json
import logging
import threading
import time
import atexit
import signal

import requests
import nats
from flask import Flask, jsonify

# ---------------------------------------------------------------------------
# Configuration
# ---------------------------------------------------------------------------
NATS_URL = os.environ.get("NATS_URL", "nats://nats-svc:4222")
NATS_SUBJECT = os.environ.get("NATS_SUBJECT", "todo.events")
NATS_QUEUE = os.environ.get("NATS_QUEUE", "broadcaster-queue")

EXTERNAL_SERVICE_URL = os.environ.get("EXTERNAL_SERVICE_URL", "")
EXTERNAL_SERVICE_TIMEOUT = int(os.environ.get("EXTERNAL_SERVICE_TIMEOUT", "5"))
BROADCASTER_AUTH_TOKEN = os.environ.get("BROADCASTER_AUTH_TOKEN", "")
PROXY_URL = os.environ.get("PROXY_URL", "")

HEALTH_CHECK_INTERVAL = int(os.environ.get("HEALTH_CHECK_INTERVAL", "30"))

BROADCASTER_PORT = int(os.environ.get("BROADCASTER_PORT", "5000"))

# ---------------------------------------------------------------------------
# Runtime state
# ---------------------------------------------------------------------------
nc = None  # NATS connection
external_healthy = True  # Assume healthy until first check fails
health_check_running = True

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s - %(levelname)s - %(message)s",
)
logger = logging.getLogger(__name__)

# Suppress Werkzeug request logs (GET /healthz, etc.) — only errors remain
logging.getLogger('werkzeug').setLevel(logging.ERROR)

# ---------------------------------------------------------------------------
# Flask app (liveness / readiness probes + /health info)
# ---------------------------------------------------------------------------
app = Flask(__name__)


@app.route("/healthz", methods=["GET"])
def healthz():
    """Liveness probe — the process is alive."""
    return jsonify({"status": "ok"}), 200


@app.route("/readyz", methods=["GET"])
def readyz():
    """Readiness probe — NATS connection is alive."""
    if nc is not None and nc.is_connected:
        return jsonify({"status": "ready"}), 200
    return jsonify({"status": "not_ready", "reason": "NATS disconnected"}), 503


@app.route("/health", methods=["GET"])
def health():
    """Detailed health info (for monitoring / debugging)."""
    return jsonify({
        "nats_connected": nc is not None and nc.is_connected,
        "external_service_healthy": external_healthy,
        "external_service_url": EXTERNAL_SERVICE_URL,
    }), 200


# ---------------------------------------------------------------------------
# External service health checker (background thread)
# ---------------------------------------------------------------------------
def _check_external_service():
    """Periodically probe the external service root URL."""
    global external_healthy
    if not EXTERNAL_SERVICE_URL:
        logger.warning("EXTERNAL_SERVICE_URL is not set — cannot verify health")
        external_healthy = False
        return

    while health_check_running:
        try:
            resp = requests.head(
                EXTERNAL_SERVICE_URL,
                timeout=EXTERNAL_SERVICE_TIMEOUT,
                allow_redirects=True,
                proxies={"http": PROXY_URL, "https": PROXY_URL} if PROXY_URL else None,
            )
            was_healthy = external_healthy
            external_healthy = resp.status_code < 500
            if was_healthy and not external_healthy:
                logger.warning("External service became unhealthy (status %s)", resp.status_code)
            elif not was_healthy and external_healthy:
                logger.info("External service recovered")
        except requests.RequestException as exc:
            if external_healthy:
                logger.warning("External service health check failed: %s", exc)
            external_healthy = False

        # Sleep in small steps so we can stop promptly
        for _ in range(HEALTH_CHECK_INTERVAL * 2):
            if not health_check_running:
                break
            time.sleep(0.5)


# ---------------------------------------------------------------------------
# NATS message handler
# ---------------------------------------------------------------------------
def _handle_todo_message(msg):
    """Process a single todo event from NATS."""
    data = json.loads(msg.data.decode("utf-8"))
    event_type = data.get("event", "unknown")
    todo_id = data.get("id", "?")
    task = data.get("task", "")
    done = data.get("done", False)

    logger.info(
        "Received %s event for todo #%s: '%s' (done=%s)",
        event_type, todo_id, task, done,
    )

    if not external_healthy:
        logger.warning(
            "Dropping %s event for todo #%s — external service unhealthy",
            event_type, todo_id,
        )
        return

    if not EXTERNAL_SERVICE_URL:
        logger.warning(
            "Dropping %s event for todo #%s — EXTERNAL_SERVICE_URL not configured",
            event_type, todo_id,
        )
        return

    payload = {
        "user": "bot",
        "message": f"A todo was {event_type}: {task} (done={done})",
    }

    # Build request URL and headers based on auth token
    request_url = EXTERNAL_SERVICE_URL
    headers = {"Content-Type": "application/json"}

    if BROADCASTER_AUTH_TOKEN and "api.telegram.org" in EXTERNAL_SERVICE_URL:
        # Telegram: token goes into the URL path
        request_url = EXTERNAL_SERVICE_URL.replace(
            "api.telegram.org/bot",
            f"api.telegram.org/bot{BROADCASTER_AUTH_TOKEN}",
        )
    elif BROADCASTER_AUTH_TOKEN:
        # Generic endpoint: token as Bearer header
        headers["Authorization"] = f"Bearer {BROADCASTER_AUTH_TOKEN}"

    try:
        resp = requests.post(
            request_url,
            json=payload,
            headers=headers,
            timeout=EXTERNAL_SERVICE_TIMEOUT,
            proxies={"http": PROXY_URL, "https": PROXY_URL} if PROXY_URL else None,
        )
        resp.raise_for_status()
        logger.info("Forwarded %s event for todo #%s — HTTP %s", event_type, todo_id, resp.status_code)
    except requests.RequestException as exc:
        logger.error("Failed to forward %s event for todo #%s: %s", event_type, todo_id, exc)


# ---------------------------------------------------------------------------
# NATS subscriber (background thread)
# ---------------------------------------------------------------------------
def _start_nats_subscriber():
    """Connect to NATS and subscribe to todo events (queue group)."""
    global nc
    try:
        nc = nats.connect(NATS_URL)
        logger.info("Connected to NATS at %s", NATS_URL)
        nc.subscribe(
            NATS_SUBJECT,
            queue=NATS_QUEUE,
            cb=_handle_todo_message,
        )
        logger.info(
            "Subscribed to '%s' (queue='%s') — ready to process todo events",
            NATS_SUBJECT, NATS_QUEUE,
        )
    except Exception as exc:
        logger.error("Failed to connect to NATS: %s", exc)
        sys.exit(1)


def _shutdown():
    """Graceful shutdown: stop threads, close NATS."""
    global health_check_running
    logger.info("Shutting down broadcaster ...")
    health_check_running = False
    if nc is not None:
        try:
            nc.close()
        except Exception:
            pass
        logger.info("NATS connection closed")


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------
def main():
    # Background threads
    nats_thread = threading.Thread(target=_start_nats_subscriber, daemon=True)
    nats_thread.start()

    health_thread = threading.Thread(target=_check_external_service, daemon=True)
    health_thread.start()

    # Graceful shutdown on SIGTERM / SIGINT
    signal.signal(signal.SIGTERM, lambda *_: (_shutdown(), sys.exit(0)))
    signal.signal(signal.SIGINT, lambda *_: (_shutdown(), sys.exit(0)))
    atexit.register(_shutdown)

    logger.info("Broadcaster starting on port %d", BROADCASTER_PORT)
    app.run(host="0.0.0.0", port=BROADCASTER_PORT)


if __name__ == "__main__":
    main()

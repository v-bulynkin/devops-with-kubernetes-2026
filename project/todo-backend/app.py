import os
import json
import logging

from flask import Flask, request, jsonify
from flask_sqlalchemy import SQLAlchemy

app = Flask(__name__)
logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')

# Suppress Werkzeug request logs (GET /todos, /healthz, etc.) — only errors remain
logging.getLogger('werkzeug').setLevel(logging.ERROR)
TODO_MAX_LENGTH = int(os.environ.get('TODO_MAX_LENGTH', 140))

# ---------------------------------------------------------------------------
# NATS integration — publish todo events (fire-and-forget; failures are logged)
# ---------------------------------------------------------------------------
import asyncio
import threading
import nats

class _NatsPublisher:
    """Wraps async nats-py 2.x client for use in synchronous Flask app."""
    def __init__(self, url, subject):
        self.url = url
        self.subject = subject
        self.nc = None
        self.loop = None
        self._start_loop()

    def _start_loop(self):
        self.loop = asyncio.new_event_loop()
        self._ready_event = threading.Event()
        def run_loop():
            asyncio.set_event_loop(self.loop)
            try:
                self.loop.run_until_complete(self._connect())
            except Exception as exc:
                logging.warning("NATS connection failed (events will not be published): %s", exc)
            finally:
                self._ready_event.set()
            self.loop.run_forever()
        t = threading.Thread(target=run_loop, daemon=True)
        t.start()
        if not self._ready_event.wait(timeout=10):
            self.nc = None
            logging.warning("NATS connection timed out")

    async def _connect(self):
        self.nc = await nats.connect(self.url)
        logging.info("NATS connected at %s", self.url)

    def publish(self, event_type, todo_id, task, done):
        if self.nc is None:
            return
        try:
            payload = json.dumps({
                "event": event_type,
                "id": todo_id,
                "task": task,
                "done": done,
            })
            coro = self.nc.publish(self.subject, payload.encode("utf-8"))
            future = asyncio.run_coroutine_threadsafe(coro, self.loop)
            future.result(timeout=2.0)
            logging.info("Published %s event for todo #%s to NATS", event_type, todo_id)
        except Exception as exc:
            logging.error("Failed to publish %s event for todo #%s: %s", event_type, todo_id, exc)

_nats_url = os.environ.get('NATS_URL', 'nats://nats-svc:4222')
_nats_subject = os.environ.get('NATS_SUBJECT', 'todo.events')
_nats_publisher = _NatsPublisher(_nats_url, _nats_subject)


def _publish_nats_event(event_type, todo_id, task, done):
    """Publish a todo event to NATS.  Non-blocking; failures are logged."""
    _nats_publisher.publish(event_type, todo_id, task, done)

# Application health state
is_healthy = True

# Database configuration
# In production, the app can use a full DATABASE_URL 
# or individual components to support secrets (e.g., DB_PASSWORD from a K8s Secret).
def get_db_uri():
    url = os.environ.get('DATABASE_URL')
    if url:
        # Compatibility with SQLAlchemy 2.0+:
        # if using postgresql://, point to psycopg2 driver explicitly
        if url.startswith("postgresql://"):
            url = url.replace("postgresql://", "postgresql+psycopg2://", 1)
        return url

    user = os.environ.get('DB_USER')
    password = os.environ.get('DB_PASSWORD')
    host = os.environ.get('DB_HOST', 'localhost')
    port = os.environ.get('DB_PORT', '5432')
    dbname = os.environ.get('DB_NAME', 'todos')

    if user and password:
        return f"postgresql+psycopg2://{user}:{password}@{host}:{port}/{dbname}"
    
    return 'sqlite:///todos.db'

app.config['SQLALCHEMY_DATABASE_URI'] = get_db_uri()
app.config['SQLALCHEMY_TRACK_MODIFICATIONS'] = False

db = SQLAlchemy(app)

# Todo model
class Todo(db.Model):
    id = db.Column(db.Integer, primary_key=True)
    task = db.Column(db.String(255), nullable=False)
    done = db.Column(db.Boolean, default=False, nullable=False)

# Create tables if they don't exist
with app.app_context():
    db.create_all()

# Get route suffix from environment (e.g., "" for production, "/staging" for staging)
ROUTE_SUFFIX = os.environ.get('ROUTE_SUFFIX', '')

@app.route(ROUTE_SUFFIX + "/healthz", methods=['GET'])
def health_check():
    if not is_healthy:
        return jsonify({"status": "unhealthy"}), 500
    return jsonify({"status": "ok"}), 200

@app.route(ROUTE_SUFFIX + "/break", methods=['POST'])
def break_app():
    global is_healthy
    is_healthy = False
    return jsonify({"status": "app is broken"}), 200

@app.route(ROUTE_SUFFIX + "/todos", methods=['GET'])
def get_todos():
    todos = Todo.query.all()
    return jsonify([{"id": todo.id, "task": todo.task, "done": todo.done} for todo in todos])

@app.route(ROUTE_SUFFIX + "/todos", methods=['POST'])
def add_todo():
    data = request.get_json()
    if data and 'todo' in data:
        todo_task = data['todo']
        logging.info(f"Received todo task: {todo_task}")
        
        if len(todo_task) > TODO_MAX_LENGTH:
            logging.error(f"Failed to add todo: Task exceeds {TODO_MAX_LENGTH} characters. Length: {len(todo_task)}")
            return jsonify({"status": "error", "message": f"Task is too long. Maximum {TODO_MAX_LENGTH} characters allowed."}), 400

        new_todo = Todo(task=todo_task)
        db.session.add(new_todo)
        db.session.commit()
        _publish_nats_event("created", new_todo.id, todo_task, new_todo.done)
        return jsonify({"status": "success"}), 201
    return jsonify({"status": "error"}), 400

@app.route(ROUTE_SUFFIX + "/todos/<int:todo_id>", methods=['PUT'])
def update_todo(todo_id):
    data = request.get_json()
    if not data or 'done' not in data:
        return jsonify({"status": "error", "message": "'done' field is required"}), 400

    todo = db.session.get(Todo, todo_id)
    if todo is None:
        return jsonify({"status": "error", "message": "Todo not found"}), 404

    todo.done = bool(data['done'])
    db.session.commit()
    logging.info(f"Updated todo {todo_id}: done={todo.done}")
    _publish_nats_event("updated", todo.id, todo.task, todo.done)
    return jsonify({"status": "success"})

@app.route(ROUTE_SUFFIX + "/todos/<int:todo_id>", methods=['DELETE'])
def delete_todo(todo_id):
    todo = db.session.get(Todo, todo_id)
    if todo is None:
        return jsonify({"status": "error", "message": "Todo not found"}), 404

    task_text = todo.task
    db.session.delete(todo)
    db.session.commit()
    logging.info(f"Deleted todo {todo_id}: '{task_text}'")
    _publish_nats_event("deleted", todo.id, task_text, False)
    return jsonify({"status": "success"})

# Enable CORS for development purposes
@app.after_request
def add_cors_headers(response):
    response.headers.add('Access-Control-Allow-Origin', '*')
    response.headers.add('Access-Control-Allow-Methods', 'GET, POST, PUT, DELETE, OPTIONS')
    response.headers.add('Access-Control-Allow-Headers', 'Content-Type')
    if request.method == 'OPTIONS':
        return response, 204
    return response

if __name__ == '__main__':
    app.run(host='0.0.0.0', port=int(os.environ.get('BACKEND_PORT', 5000)))

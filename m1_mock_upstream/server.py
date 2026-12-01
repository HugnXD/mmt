import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit

HOST = "0.0.0.0"
PORT = 8080
NAME = os.environ.get("UPSTREAM_NAME", "mock-upstream")

MAX_DEMO_LARGE_BYTES = 16 * 1024 * 1024
CHUNK = b"A" * (64 * 1024)


class Handler(BaseHTTPRequestHandler):
    def _handle(self):
        parsed = urlsplit(self.path)

        if parsed.path == "/large":
            self._large(parsed)
            return

        length = int(self.headers.get("Content-Length", "0") or "0")
        body = self.rfile.read(length) if length > 0 else b""

        payload = {
            "upstream": NAME,
            "method": self.command,
            "path": parsed.path,
            "query": parsed.query,
            "host": self.headers.get("Host"),
            "module1_site_id": self.headers.get("X-Module1-Site-ID"),
            "module1_original_host": self.headers.get("X-Module1-Original-Host"),
            "module1_original_path": self.headers.get("X-Module1-Original-Path"),
            "content_type": self.headers.get("Content-Type"),
            "body": body.decode("utf-8", errors="replace"),
        }

        encoded = json.dumps(payload, indent=2).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("X-Mock-Upstream", NAME)
        self.send_header("Content-Length", str(len(encoded)))
        self.end_headers()
        self.wfile.write(encoded)

    def _large(self, parsed):
        params = parse_qs(parsed.query)
        try:
            size = int(params.get("bytes", ["2097152"])[0])
        except ValueError:
            size = 2097152

        size = max(0, min(size, MAX_DEMO_LARGE_BYTES))

        self.send_response(200)
        self.send_header("Content-Type", "application/octet-stream")
        self.send_header("Content-Length", str(size))
        self.send_header("X-Mock-Upstream", NAME)
        self.send_header("X-Mock-Large-Bytes", str(size))
        self.end_headers()

        if self.command == "HEAD":
            return

        remaining = size
        while remaining > 0:
            piece = CHUNK if remaining >= len(CHUNK) else CHUNK[:remaining]
            self.wfile.write(piece)
            remaining -= len(piece)

    do_GET = _handle
    do_HEAD = _handle
    do_POST = _handle
    do_PUT = _handle
    do_PATCH = _handle
    do_DELETE = _handle

    def log_message(self, fmt, *args):
        print(f"[{NAME}] " + (fmt % args), flush=True)


if __name__ == "__main__":
    print(f"[{NAME}] listening on {HOST}:{PORT}", flush=True)
    ThreadingHTTPServer((HOST, PORT), Handler).serve_forever()

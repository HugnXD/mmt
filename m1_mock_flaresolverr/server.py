import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HOST = "0.0.0.0"
PORT = 8080
CALLS = 0


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/health":
            self.send_response(200)
            self.end_headers()
            self.wfile.write(b"ok\n")
            return

        if self.path == "/stats":
            body = json.dumps({"request_get_calls": CALLS}).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return

        self.send_response(404)
        self.end_headers()

    def do_POST(self):
        global CALLS

        if self.path != "/v1":
            self.send_response(404)
            self.end_headers()
            return

        length = int(self.headers.get("Content-Length", "0") or "0")
        raw = self.rfile.read(length)

        try:
            payload = json.loads(raw.decode("utf-8"))
            if payload.get("cmd") != "request.get":
                raise ValueError("mock only supports request.get")

            target = str(payload.get("url") or "")
            if not target:
                raise ValueError("missing url")

            CALLS += 1

            html = (
                "<!doctype html><html><body>"
                "<h1>Mock FlareSolverr solved page</h1>"
                f"<p id=\"target\">{target}</p>"
                "</body></html>"
            )

            reply = {
                "status": "ok",
                "message": "",
                "solution": {
                    "url": target,
                    "status": 200,
                    "headers": {
                        "Content-Type": "text/html; charset=utf-8",
                        "X-Mock-FlareSolverr": "used",
                    },
                    "response": html,
                    "cookies": [
                        {
                            "name": "cf_clearance",
                            "value": "mock-clearance",
                            "domain": "example.test",
                            "path": "/",
                        }
                    ],
                    "userAgent": "MockFlareSolverrBrowser/1.0",
                },
                "startTimestamp": 1,
                "endTimestamp": 2,
                "version": "mock-1.0",
            }

            encoded = json.dumps(reply).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(encoded)))
            self.end_headers()
            self.wfile.write(encoded)

        except Exception as exc:
            encoded = json.dumps({
                "status": "error",
                "message": str(exc),
                "solution": {},
            }).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(encoded)))
            self.end_headers()
            self.wfile.write(encoded)

    def log_message(self, fmt, *args):
        print("[mock-flaresolverr] " + (fmt % args), flush=True)


if __name__ == "__main__":
    print(f"[mock-flaresolverr] listening on {HOST}:{PORT}", flush=True)
    ThreadingHTTPServer((HOST, PORT), Handler).serve_forever()

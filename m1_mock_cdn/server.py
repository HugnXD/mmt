from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HOST = "0.0.0.0"
PORT = 8080

SVG = (
    '<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40">'
    '<rect width="120" height="40" rx="6" fill="#222"/>'
    '<text x="12" y="26" font-family="sans-serif" font-size="16" fill="white">'
    'Module 1</text></svg>'
).encode("utf-8")

ASSETS = {
    "/assets/app.css": (
        "text/css; charset=utf-8",
        b"body { font-family: sans-serif; } .module1 { display: block; }\n",
    ),
    "/assets/app.js": (
        "application/javascript; charset=utf-8",
        b'console.log("module1 asset proxy");\n',
    ),
    "/assets/logo.svg": (
        "image/svg+xml",
        SVG,
    ),
}

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        self._serve(True)

    def do_HEAD(self):
        self._serve(False)

    def _serve(self, include_body):
        item = ASSETS.get(self.path)
        if item is None:
            self.send_response(404)
            self.end_headers()
            return

        content_type, body = item
        self.send_response(200)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "public, max-age=60")
        self.send_header("ETag", '"module1-demo"')
        self.end_headers()

        if include_body:
            self.wfile.write(body)

    def log_message(self, fmt, *args):
        print("[mock-cdn] " + (fmt % args), flush=True)

if __name__ == "__main__":
    print(f"[mock-cdn] listening on {HOST}:{PORT}", flush=True)
    ThreadingHTTPServer((HOST, PORT), Handler).serve_forever()

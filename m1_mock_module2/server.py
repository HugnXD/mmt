import base64
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import time
from urllib.parse import parse_qs, urlsplit

HOST = "0.0.0.0"
PORT = 8080
CONTRACT_A_CALLS = 0
CONTRACT_A_DELAY_MS = 0


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/health":
            self.send_response(200)
            self.end_headers()
            self.wfile.write(b"ok\n")
            return

        if self.path == "/stats":
            encoded = json.dumps({
                "contract_a_calls": CONTRACT_A_CALLS
            }).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(encoded)))
            self.end_headers()
            self.wfile.write(encoded)
            return

        self.send_response(404)
        self.end_headers()

    def do_POST(self):
        global CONTRACT_A_CALLS, CONTRACT_A_DELAY_MS

        parsed = urlsplit(self.path)

        if parsed.path == "/control/delay":
            try:
                params = parse_qs(parsed.query)
                delay_ms = int(params.get("ms", ["0"])[0])

                if delay_ms < 0 or delay_ms > 30000:
                    raise ValueError(
                        "delay must be between 0 and 30000 ms"
                    )

                CONTRACT_A_DELAY_MS = delay_ms

                encoded = json.dumps({
                    "delay_ms": CONTRACT_A_DELAY_MS
                }).encode("utf-8")

                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header(
                    "Content-Length",
                    str(len(encoded)),
                )
                self.end_headers()
                self.wfile.write(encoded)

            except Exception as exc:
                encoded = json.dumps({
                    "error": str(exc)
                }).encode("utf-8")

                self.send_response(400)
                self.send_header("Content-Type", "application/json")
                self.send_header(
                    "Content-Length",
                    str(len(encoded)),
                )
                self.end_headers()
                self.wfile.write(encoded)

            return

        if CONTRACT_A_DELAY_MS > 0:
            time.sleep(CONTRACT_A_DELAY_MS / 1000.0)

        if self.path != "/contract-a/process":
            self.send_response(404)
            self.end_headers()
            return

        CONTRACT_A_CALLS += 1

        length = int(self.headers.get("Content-Length", "0") or "0")
        raw = self.rfile.read(length)

        try:
            payload = json.loads(raw.decode("utf-8"))
            original_response = payload["response"]
            original_headers = dict(original_response.get("headers") or {})
            body = base64.b64decode(original_response.get("body_base64", ""))

            content_type = original_headers.get("Content-Type", "")
            if "application/json" in content_type:
                obj = json.loads(body.decode("utf-8"))
                obj["contract_a"] = {
                    "processed_by": "mock-module2",
                    "site_id": payload.get("site_id"),
                    "script_name": payload.get("script_name"),
                    "request_method": payload.get("request", {}).get("method"),
                    "request_url": payload.get("request", {}).get("url"),
                    "proxy_base_url": payload.get("proxy_base_url"),
                }
                modified_body = json.dumps(obj, indent=2).encode("utf-8")
            else:
                modified_body = body + b"\n<!-- processed by mock-module2 -->\n"

            original_headers["X-Proxied-By"] = "My-MultiSite-Proxy"
            original_headers["X-Contract-A-Processor"] = "mock-module2"
            original_headers["X-Contract-A-Script"] = str(payload.get("script_name", ""))

            reply = {
                "status": "success",
                "modified_response": {
                    "status_code": int(original_response.get("status_code", 200)),
                    "headers": original_headers,
                    "body_base64": base64.b64encode(modified_body).decode("ascii"),
                },
            }

            encoded = json.dumps(reply).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(encoded)))
            self.end_headers()
            self.wfile.write(encoded)

        except Exception as exc:
            encoded = json.dumps({"status": "error", "error": str(exc)}).encode("utf-8")
            self.send_response(500)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(encoded)))
            self.end_headers()
            self.wfile.write(encoded)

    def log_message(self, fmt, *args):
        print("[mock-module2] " + (fmt % args), flush=True)


if __name__ == "__main__":
    print(f"[mock-module2] listening on {HOST}:{PORT}", flush=True)
    ThreadingHTTPServer((HOST, PORT), Handler).serve_forever()

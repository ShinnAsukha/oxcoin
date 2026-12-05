import http.server
import pathlib

ROOT = pathlib.Path(__file__).resolve().parent.parent

ROUTES = {
    "/": ROOT / "public-website" / "index.html",
    "/public-website": ROOT / "public-website" / "index.html",
    "/public-website/": ROOT / "public-website" / "index.html",
    "/explorer": ROOT / "explorer" / "index.html",
    "/explorer/": ROOT / "explorer" / "index.html",
    "/mining-dashboard": ROOT / "mining-dashboard" / "index.html",
    "/mining-dashboard/": ROOT / "mining-dashboard" / "index.html",
    "/admin-dashboard": ROOT / "admin-dashboard" / "index.html",
    "/admin-dashboard/": ROOT / "admin-dashboard" / "index.html",
    "/wallet-web": ROOT / "wallet-web" / "index.html",
    "/wallet-web/": ROOT / "wallet-web" / "index.html",
    "/customer-dashboard": ROOT / "customer-dashboard" / "index.html",
    "/customer-dashboard/": ROOT / "customer-dashboard" / "index.html",
}


class PortalHandler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        path = self.path.split("?")[0]
        target = ROUTES.get(path)
        if target and target.is_file():
            data = target.read_bytes()
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        self.send_response(404)
        self.end_headers()

    def log_message(self, format, *args):
        pass


if __name__ == "__main__":
    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 19460), PortalHandler)
    print("OXCoin Web Portals listening on http://127.0.0.1:19460", flush=True)
    srv.serve_forever()

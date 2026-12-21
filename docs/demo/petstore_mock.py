"""In-memory Pet Store on localhost:18080, only for the mcp.tape demo."""
import json
from http.server import BaseHTTPRequestHandler, HTTPServer

pets = [{"id": 1, "name": "Luna", "price": 30}]


class Handler(BaseHTTPRequestHandler):
    def reply(self, status, body):
        data = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        self.reply(200, pets) if self.path == "/pets" else self.reply(404, {"error": "not found"})

    def do_POST(self):
        if self.path != "/pets":
            return self.reply(404, {"error": "not found"})
        pet = {"id": len(pets) + 1, **json.loads(self.rfile.read(int(self.headers["Content-Length"])))}
        pets.append(pet)
        self.reply(201, pet)

    def log_message(self, *args):
        pass


HTTPServer(("127.0.0.1", 18080), Handler).serve_forever()

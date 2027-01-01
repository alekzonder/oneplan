import json
import os
import subprocess
import sys
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path


class ProbeTest(unittest.TestCase):
    def setUp(self):
        self.card = {"key": "TEST-1", "version": 7, "summary": "private text",
                     "project": {"primary": {"shortId": 30},
                                 "secondary": [{"id": "20"}, {"shortId": 10}]}}
        self.links = []
        self.writes = []
        self.status = 200
        self.after = {"primary": None, "secondary": [{"id": n} for n in (30, 20, 10)]}
        case = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def reply(self, body, code=200):
                self.send_response(code)
                self.end_headers()
                self.wfile.write(json.dumps(body).encode())

            def do_GET(self):
                case.assertEqual(self.headers["Authorization"], "OAuth dummy-secret")
                case.assertEqual(self.headers["X-Org-ID"], "demo")
                if self.path == "/v3/issues/TEST-1/links":
                    return self.reply(case.links)
                case.assertTrue(self.path.startswith("/v3/issues/TEST-1?fields=project"))
                self.reply(case.card)

            def do_PATCH(self):
                case.writes.append((self.path, json.loads(self.rfile.read(int(self.headers["Content-Length"])))))
                if case.status == 200:
                    case.card.update(version=8, project=case.after)
                self.reply({"key": "TEST-1", "message": "dummy-secret"}, case.status)

        srv = HTTPServer(("127.0.0.1", 0), Handler)
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        threading.Thread(target=srv.serve_forever, args=(0.01,), daemon=True).start()
        self.env = dict(os.environ, TRACKER_API_URL=f"http://127.0.0.1:{srv.server_port}/v3",
                        TRACKER_TOKEN="dummy-secret", TRACKER_ORG_ID="demo", TRACKER_CLOUD="false")

    def probe(self, *args, ok=True, queue="TEST"):
        result = subprocess.run([sys.executable, Path(__file__).with_name("tracker_demote.py"),
                                 "--queue", queue, "TEST-1", "30", *args],
                                capture_output=True, text=True, env=self.env, timeout=5)
        output = result.stdout + result.stderr
        self.assertNotIn("dummy-secret", output)
        self.assertNotIn("private text", output)
        self.assertNotIn("Traceback", output)
        self.assertEqual(result.returncode == 0, ok, output)
        return output

    def preview(self):
        digest = self.probe().split("--apply ")[1].strip()
        self.assertEqual(self.writes, [])
        return digest

    def test_once(self):
        digest = self.preview()
        self.assertIn("verified", self.probe("--apply", digest))
        self.assertIn("already", self.probe("--apply", digest))
        self.assertEqual(self.writes, [("/v3/issues/TEST-1?version=7",
                                        {"project": {"primary": None, "secondary": [10, 20, 30]}})])

    def test_refuse(self):
        digest = self.preview()
        self.probe("--apply", digest, ok=False, queue="OTHER")
        for self.links in (None, [{}], [{"type": {"id": ["subtask"]}, "direction": "outward",
                                         "object": {"key": "TEST-2"}}],
                           [{"type": {"id": "subtask"}, "direction": "inward",
                             "object": {"key": 12}}], [{"type": {"id": "subtask"}, "direction": "outward",
                                         "object": {"key": "TEST-2"}}]):
            self.probe("--apply", digest, ok=False)
        self.links = []
        self.card["version"] = 8
        self.probe("--apply", digest, ok=False)
        self.card["version"] = 7
        self.card["project"]["secondary"].pop()
        self.probe("--apply", digest, ok=False)
        del self.card["project"]["secondary"]
        self.probe("--apply", digest, ok=False)
        self.assertEqual(self.writes, [])

    def test_denial(self):
        self.status = 403
        self.assertIn("403", self.probe("--apply", self.preview(), ok=False))
        self.assertEqual(len(self.writes), 1)

    def test_incomplete_confirmation(self):
        del self.after["primary"]
        self.assertIn("unconfirmed", self.probe("--apply", self.preview(), ok=False))
        self.assertEqual(len(self.writes), 1)

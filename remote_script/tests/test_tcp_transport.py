# Tests of the Windows transport: TcpListener on 127.0.0.1 with a key file, inside the
# real Live13CLI transport. They run on any platform (USE_TCP is switched on by hand).
import functools
import json
import os
import socket
import time
import unittest
from unittest import mock

import support  # first: puts the Live stand-ins on sys.path
import Live
import Live13CLI as T
from Live13CLI.tcp_listener import TcpListener
from support import new_dir


class TcpCase(unittest.TestCase):
    """A Live13CLI instance on a free TCP port, with its key file in its own folder."""

    def setUp(self):
        self.dir = new_dir()
        self.addCleanup(self._rm, self.dir)
        for p in (mock.patch.object(T, "USE_TCP", True),
                  mock.patch.object(T, "SOCK_DIR", self.dir),
                  mock.patch.object(T, "SOCK_PATH", None),
                  mock.patch.object(T, "TcpListener", functools.partial(TcpListener, port=0))):
            p.start()
            self.addCleanup(p.stop)
        self.clients = []
        self.surface = None

    @staticmethod
    def _rm(path):
        import shutil
        shutil.rmtree(path, True)

    def start(self):
        self.surface = T.Live13CLI(Live.Song.Song())
        self.addCleanup(self.stop)
        return self.surface

    def stop(self):
        for c in self.clients:
            c.close()
        if self.surface is not None and self.surface._server is not None:
            self.surface.disconnect()

    def key_file(self):
        with open(os.path.join(self.dir, "key")) as f:
            address, key = f.read().split()
        host, port = address.rsplit(":", 1)
        return host, int(port), key

    def ask(self, request):
        host, port, _ = self.key_file()
        c = socket.create_connection((host, port), timeout=2)
        self.clients.append(c)
        c.setblocking(False)
        c.send(json.dumps(request).encode() + b"\n")
        buf = b""
        for _ in range(100):
            self.surface._pump()
            try:
                buf += c.recv(1 << 20)
            except BlockingIOError:
                time.sleep(0.005)
            if b"\n" in buf:
                break
        return json.loads(buf.split(b"\n")[0])


class TcpTransportTest(TcpCase):

    def test_it_listens_on_this_computer_only_and_writes_a_key_file(self):
        self.start()
        host, port, key = self.key_file()
        self.assertEqual(host, "127.0.0.1")
        self.assertEqual(self.surface._server.getsockname(), ("127.0.0.1", port))
        self.assertEqual(len(key), 32)
        self.assertTrue(any("listening on 127.0.0.1:%d" % port in m for m in self.surface.logged), self.surface.logged)

    def test_a_request_with_the_key_runs(self):
        self.start()
        reply = self.ask({"cmd": "ping", "auth": self.key_file()[2]})
        self.assertTrue(reply["ok"], reply)

    def test_a_request_without_the_key_or_with_a_wrong_key_is_refused(self):
        self.start()
        for request in ({"cmd": "ping"}, {"cmd": "ping", "auth": "0" * 32}, {"cmd": "ping", "auth": 5}):
            reply = self.ask(request)
            self.assertEqual(reply["error"], "bad-key", request)

    def test_the_key_never_reaches_the_handlers(self):
        self.start()
        seen = []
        real = T.handlers.run
        with mock.patch.object(T.handlers, "run", side_effect=lambda s, r: seen.append(dict(r)) or real(s, r)):
            self.ask({"cmd": "ping", "auth": self.key_file()[2]})
        self.assertEqual(seen, [{"cmd": "ping"}])

    def test_teardown_removes_its_own_key_file_only(self):
        first = self.start()
        _, _, first_key = self.key_file()
        # Live starts the script twice: a newer copy has written its own key file
        path = os.path.join(self.dir, "key")
        with open(path, "w") as f:
            f.write("127.0.0.1:1\nnewer\n")
        first.disconnect()
        self.assertTrue(os.path.exists(path))
        second = T.Live13CLI(Live.Song.Song())
        second.disconnect()
        self.assertFalse(os.path.exists(path))

    def test_logs_are_written_beside_the_key_file(self):
        self.start()
        self.surface._note("test", "hello")
        with open(os.path.join(self.dir, "events.log")) as f:
            self.assertIn("hello", f.read())

    def test_a_port_in_use_is_reported_once_and_never_raised_into_live(self):
        busy = socket.socket()
        busy.bind(("127.0.0.1", 0))
        busy.listen(1)
        self.addCleanup(busy.close)
        with mock.patch.object(T, "TcpListener", functools.partial(TcpListener, port=busy.getsockname()[1])):
            self.start()
        self.assertIsNone(self.surface._server)
        self.assertTrue(any("could not start" in m for m in self.surface.logged), self.surface.logged)


if __name__ == "__main__":
    unittest.main()

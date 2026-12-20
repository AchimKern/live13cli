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
from Live13CLI.tcp_listener import TcpListener, load_network_config
from support import new_dir


class TcpCase(unittest.TestCase):
    """A Live13CLI instance on a free TCP port, with its key file in its own folder."""

    def setUp(self):
        self.dir = new_dir()
        self.addCleanup(self._rm, self.dir)
        for p in (mock.patch.object(T, "USE_TCP", True),
                  mock.patch.object(T, "SOCK_DIR", self.dir),
                  mock.patch.object(T, "SOCK_PATH", None),
                  ):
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

    def test_two_overlapping_copies_both_start_and_the_newer_one_is_named(self):
        # Live may start the next copy of the script before it stops the previous one
        older = self.start()
        newer = T.Live13CLI(Live.Song.Song())
        self.assertIsNotNone(newer._server)
        self.assertEqual(self.key_file()[1], newer._listener.port)
        older.disconnect()
        self.surface = newer  # ask() pumps it; stop() tears it down
        self.assertTrue(self.ask({"cmd": "ping", "auth": self.key_file()[2]})["ok"])

    def test_a_restart_with_connections_just_closed_starts_again(self):
        first = self.start()
        self.ask({"cmd": "ping", "auth": self.key_file()[2]})
        first.disconnect()  # closes the connection from the script's side (TIME_WAIT)
        second = T.Live13CLI(Live.Song.Song())
        self.addCleanup(lambda: second._server is not None and second.disconnect())
        self.assertIsNotNone(second._server)

    def test_a_refused_request_frees_its_connection_slot(self):
        self.start()
        self.ask({"cmd": "ping", "auth": "wrong"})
        for _ in range(5):
            self.surface._pump()
        self.assertEqual(self.surface._conns, [])

    def test_a_key_file_that_cannot_be_written_closes_the_socket(self):
        listener = TcpListener(self.dir)
        with mock.patch.object(TcpListener, "_write_key", side_effect=PermissionError("busy")):
            with self.assertRaises(PermissionError):
                listener.open()
        self.assertIsNone(listener._key)
        probe = socket.socket()
        self.addCleanup(probe.close)
        self.assertNotEqual(probe.connect_ex(("127.0.0.1", listener.port)), 0, "the port is still listening")

    def test_the_key_file_replace_is_retried_while_a_reader_holds_it(self):
        listener = TcpListener(self.dir)
        real = os.replace
        calls = []

        def flaky(src, dst):
            calls.append(1)
            if len(calls) < 3:
                raise PermissionError("in use")
            return real(src, dst)
        with mock.patch.object(os, "replace", flaky):
            srv = listener.open()
        self.addCleanup(srv.close)
        self.assertEqual(len(calls), 3)
        self.assertEqual(self.key_file()[2], listener._key)

    def test_a_port_in_use_is_reported_once_and_never_raised_into_live(self):
        busy = socket.socket()
        busy.bind(("127.0.0.1", 0))
        busy.listen(1)
        self.addCleanup(busy.close)
        with mock.patch.object(T, "TcpListener", functools.partial(TcpListener, port=busy.getsockname()[1])):
            self.start()
        self.assertIsNone(self.surface._server)
        self.assertTrue(any("could not start" in m for m in self.surface.logged), self.surface.logged)



def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


class NetworkTransportTest(TcpCase):
    """The Push 3 setup: network.json beside the script names a fixed port and a key."""

    KEY = "k" * 32

    def setUp(self):
        super().setUp()
        self.port = free_port()
        # 127.0.0.1 in tests: listening on every address makes Windows ask to open the firewall
        for p in (mock.patch.object(T, "NETWORK", {"port": self.port, "key": self.KEY}),
                  mock.patch.object(T, "NETWORK_HOST", "127.0.0.1")):
            p.start()
            self.addCleanup(p.stop)

    def ask_network(self, request):
        c = socket.create_connection(("127.0.0.1", self.port), timeout=2)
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

    def test_it_listens_on_the_network_address_and_fixed_port_and_writes_no_key_file(self):
        self.assertEqual(T.__dict__["NETWORK_HOST"], "127.0.0.1")  # patched; the script's own value:
        self.assertIn('NETWORK_HOST = "0.0.0.0"', open(T.__file__).read())
        self.start()
        self.assertEqual((self.surface._listener.host, self.surface._listener.port), ("127.0.0.1", self.port))
        self.assertFalse(os.path.exists(os.path.join(self.dir, "key")))

    def test_a_tcp_peer_is_not_checked_for_a_user(self):
        # Linux reports uid -1 for a TCP peer; the Push refused every connection that way
        with mock.patch.object(T, "_peer_uid", lambda sock: 4294967295):
            self.start()
            self.assertTrue(self.ask_network({"cmd": "ping", "auth": self.KEY})["ok"])

    def test_only_a_request_with_the_configured_key_runs(self):
        self.start()
        self.assertTrue(self.ask_network({"cmd": "ping", "auth": self.KEY})["ok"])
        self.assertEqual(self.ask_network({"cmd": "ping", "auth": "x" * 32})["error"], "bad-key")
        self.assertEqual(self.ask_network({"cmd": "ping"})["error"], "bad-key")

    def test_a_second_copy_waits_for_the_port_and_takes_it_when_the_first_lets_go(self):
        # Live may start the next copy before it stops the previous one; never two listeners
        older = self.start()
        with mock.patch.object(T, "PORT_RETRY_S", 0):
            newer = T.Live13CLI(Live.Song.Song())
            self.assertIsNone(newer._server, "the port is held: the second copy must not share it")
            newer._pump()
            self.assertIsNone(newer._server)
            older.disconnect()
            newer._pump()
        self.surface = newer
        self.assertIsNotNone(newer._server)
        self.assertTrue(self.ask_network({"cmd": "ping", "auth": self.KEY})["ok"])

    def test_a_copy_that_never_gets_the_port_gives_up_with_a_message(self):
        self.start()
        with mock.patch.object(T, "PORT_RETRY_S", 0), mock.patch.object(T, "PORT_WAIT_S", 0):
            second = T.Live13CLI(Live.Song.Song())
            self.addCleanup(second.disconnect)
            second._pump()
        self.assertIsNone(second._server)
        self.assertIsNone(second._port_wait_until)
        self.assertTrue(any("picked in two slots" in m for m in second.logged), second.logged)

    def test_a_restart_with_connections_just_closed_starts_again_on_the_same_port(self):
        first = self.start()
        self.ask_network({"cmd": "ping", "auth": self.KEY})
        first.disconnect()
        self.surface = T.Live13CLI(Live.Song.Song())
        self.assertIsNotNone(self.surface._server)
        self.assertTrue(self.ask_network({"cmd": "ping", "auth": self.KEY})["ok"])


class NetworkConfigTest(unittest.TestCase):
    def setUp(self):
        self.dir = new_dir()
        self.addCleanup(TcpCase._rm, self.dir)

    def write(self, cfg):
        with open(os.path.join(self.dir, "network.json"), "w") as f:
            json.dump(cfg, f)

    def test_no_file_means_no_network(self):
        self.assertIsNone(load_network_config(self.dir))

    def test_a_good_file_is_read(self):
        self.write({"port": 47013, "key": "a" * 64})
        self.assertEqual(load_network_config(self.dir), {"port": 47013, "key": "a" * 64})

    def test_a_short_key_or_a_bad_port_is_refused(self):
        for cfg in ({"port": 47013, "key": "short"}, {"port": 80, "key": "a" * 64}, {"port": "47013", "key": "a" * 64}):
            self.write(cfg)
            with self.assertRaises(ValueError):
                load_network_config(self.dir)

    def test_a_broken_file_stops_the_script_with_a_message_and_never_raises_into_live(self):
        with mock.patch.object(T, "NETWORK_ERROR", ValueError("network.json: key must be text")):
            surface = T.Live13CLI(Live.Song.Song())
        self.assertIsNone(surface._server)
        self.assertTrue(any("network.json" in m for m in surface.logged), surface.logged)


if __name__ == "__main__":
    unittest.main()

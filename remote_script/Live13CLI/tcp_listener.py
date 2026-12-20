# TcpListener: the Live13CLI connection over TCP, in two setups.
#
# Windows, where Live's Python has no Unix sockets: it listens on this computer only
# (127.0.0.1) and admits a request only when it carries the key this listener wrote into a
# file in the user's own folder: the stand-in for the Unix socket's "same user" check (a TCP
# port on 127.0.0.1 is open to every program and every user of the computer).
#
# The network (Push 3 standalone): a network.json beside the script names a fixed port and a
# key, made by `install.sh --push` together with the computer's copy of the key. It listens on
# every address and admits only requests with that key. The key crosses the Wi-Fi unencrypted:
# anyone listening on the same network could copy it.
import json
import os
import secrets
import socket
import time

KEY_FILE = "key"
NETWORK_FILE = "network.json"
AUTH_FIELD = "auth"  # the request field that carries the key ("key" is the idempotency key)
MIN_KEY_CHARS = 32


def load_network_config(folder):
    """The network setup from network.json in `folder`: {"port": int, "key": str}, or None when
    there is no such file. A file that is there but wrong raises, so it is never silently ignored."""
    path = os.path.join(folder, NETWORK_FILE)
    try:
        with open(path) as f:
            cfg = json.load(f)
    except FileNotFoundError:
        return None
    port, key = cfg.get("port"), cfg.get("key")
    if not isinstance(port, int) or not 1024 <= port <= 65535:
        raise ValueError("%s: port must be a number from 1024 to 65535" % path)
    if not isinstance(key, str) or len(key) < MIN_KEY_CHARS:
        raise ValueError("%s: key must be text of at least %d characters" % (path, MIN_KEY_CHARS))
    return {"port": port, "key": key}


class TcpListener(object):
    """Opens the listening socket, checks each request's key, and closes again. With no key
    given it makes one, writes it into the key file and removes that file when closed; with a
    key given (the network setup) it writes no file."""

    def __init__(self, folder, host="127.0.0.1", port=0, key=None):
        self.folder = folder
        self.host = host
        # 0: a free port at each start, named in the key file. A fixed port would fail
        # while the previous copy of the script still holds it, or while its closed
        # connections linger in TIME_WAIT (Windows refuses an exclusive bind then).
        # The network setup needs a fixed port: see _share_port.
        self.port = port
        self._given_key = key
        self._key = None
        self._key_path = os.path.join(folder, KEY_FILE)

    def open(self):
        """Bind, listen and write the key file. Returns the non-blocking server socket."""
        os.makedirs(self.folder, exist_ok=True)
        srv = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        if hasattr(socket, "SO_EXCLUSIVEADDRUSE"):  # Windows: no other program may bind the same port
            srv.setsockopt(socket.SOL_SOCKET, socket.SO_EXCLUSIVEADDRUSE, 1)
        elif self._given_key is not None:
            self._share_port(srv)
        try:
            srv.bind((self.host, self.port))
            srv.listen(128)
            srv.setblocking(False)
            self.port = srv.getsockname()[1]
            if self._given_key is not None:
                self._key = self._given_key
            else:
                self._key = secrets.token_hex(16)
                self._write_key("%s:%d\n%s\n" % (self.host, self.port, self._key))
        except OSError:
            srv.close()
            self._key = None
            raise
        return srv

    def authorize(self, request):
        """True when the request carries this listener's key. The key is removed from the
        request either way, so it never reaches the handlers or a reply."""
        given = request.pop(AUTH_FIELD, None)
        return self._key is not None and isinstance(given, str) and secrets.compare_digest(given, self._key)

    @staticmethod
    def _share_port(srv):
        """Let a fixed port be bound again at once. Live may start the next copy of the script
        before it stops the previous one, and a restart finds the old connections in TIME_WAIT:
        SO_REUSEPORT (Linux, macOS) lets both copies listen for that moment; a request the old
        copy takes then gets "restarting", which the client retries."""
        srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        if hasattr(socket, "SO_REUSEPORT"):
            srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEPORT, 1)

    def close(self):
        """Remove the key file, but only while it still holds this listener's key (Live
        starts the script twice: the newer copy's file must stay)."""
        if self._given_key is not None:  # the network setup wrote no file
            self._key = None
            return
        try:
            with open(self._key_path) as f:
                ours = f.read().split("\n")[1] == self._key
            if ours:  # after the file is closed: Windows cannot remove an open file
                os.remove(self._key_path)
        except (OSError, IndexError):
            pass
        self._key = None

    def _write_key(self, text, tries=5):
        tmp = self._key_path + ".tmp"
        with open(tmp, "w") as f:
            f.write(text)
        for attempt in range(tries):  # a client reading the old file blocks the replace on Windows
            try:
                os.replace(tmp, self._key_path)  # a client never reads a half-written file
                return
            except PermissionError:
                if attempt == tries - 1:
                    raise
                time.sleep(0.01)  # at most 40 ms, once, while the script starts

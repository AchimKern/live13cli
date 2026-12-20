# TcpListener: the Live13CLI connection on Windows, where Live's Python has no Unix
# sockets. It listens on a TCP port on this computer only (127.0.0.1) and admits a
# request only when it carries the key this listener wrote into a file in the user's
# own folder: the stand-in for the Unix socket's "same user" check (a TCP port on
# 127.0.0.1 is open to every program and every user of the computer).
import os
import secrets
import socket
import time

KEY_FILE = "key"
AUTH_FIELD = "auth"  # the request field that carries the key ("key" is the idempotency key)


class TcpListener(object):
    """Opens the listening socket, writes the key file, checks each request's key,
    and removes its key file again when closed."""

    def __init__(self, folder, host="127.0.0.1", port=0):
        self.folder = folder
        self.host = host
        # 0: a free port at each start, named in the key file. A fixed port would fail
        # while the previous copy of the script still holds it, or while its closed
        # connections linger in TIME_WAIT (Windows refuses an exclusive bind then).
        self.port = port
        self._key = None
        self._key_path = os.path.join(folder, KEY_FILE)

    def open(self):
        """Bind, listen and write the key file. Returns the non-blocking server socket."""
        os.makedirs(self.folder, exist_ok=True)
        srv = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        if hasattr(socket, "SO_EXCLUSIVEADDRUSE"):  # Windows: no other program may bind the same port
            srv.setsockopt(socket.SOL_SOCKET, socket.SO_EXCLUSIVEADDRUSE, 1)
        try:
            srv.bind((self.host, self.port))
            srv.listen(128)
            srv.setblocking(False)
            self.port = srv.getsockname()[1]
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

    def close(self):
        """Remove the key file, but only while it still holds this listener's key (Live
        starts the script twice: the newer copy's file must stay)."""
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

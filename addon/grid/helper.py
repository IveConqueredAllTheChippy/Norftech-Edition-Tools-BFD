"""The add-on's side of the tile helper's JSON-lines protocol (`sdk-tiles serve --stdio`)."""

import json
import os
import subprocess
import threading
import time

LINE_LIMIT = 1_000_000
RESTART_EVERY = 60.0
ID_LIMIT = 100_000


class HelperError(Exception):
    pass


class HelperClient:
    """One helper per Blender session. Replies are collected by a reader thread; the UI polls `take`."""

    def __init__(self, argv, clock=time.monotonic, popen=subprocess.Popen, windows=None):
        self.argv = list(argv)
        self._windows = (os.name == "nt") if windows is None else windows
        self._clock, self._popen = clock, popen
        self._proc = None
        self._started = -RESTART_EVERY
        self._lock = threading.Lock()
        self._results = []
        self._ids = 0
        self.inflight = {}
        self.lost = []          # units the helper was drawing when it ended
        self.last_error = ""

    # --- process -----------------------------------------------------------------------
    def alive(self):
        return self._proc is not None and self._proc.poll() is None

    def start(self):
        if self.alive():
            return True
        if self._clock() - self._started < RESTART_EVERY:
            return False                      # once a minute at most
        self._started = self._clock()
        try:
            options = {}
            if self._windows:   # a console program started from Blender would open its own window for the session
                options["creationflags"] = getattr(subprocess, "CREATE_NO_WINDOW", 0x08000000)
            self._proc = self._popen(self.argv, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                     stderr=subprocess.DEVNULL, text=True, bufsize=1, **options)
        except OSError:
            self._proc = None
            self.last_error = "The tile helper could not be started."
            return False
        threading.Thread(target=self._read, args=(self._proc,), daemon=True).start()
        return True

    def _read(self, proc):
        for line in proc.stdout:
            if len(line) > LINE_LIMIT:
                continue
            try:
                reply = json.loads(line)
            except ValueError:
                continue
            if isinstance(reply, dict):
                with self._lock:
                    self._results.append(reply)
        with self._lock:                       # the process ended: what it was drawing is lost
            for request_id, units in list(self.inflight.items()):
                self.lost.extend(units)
                del self.inflight[request_id]

    def _send(self, cmd, args):
        if not self.alive() and not self.start():
            raise HelperError(self.last_error or "The tile helper is not running.")
        self._ids = (self._ids + 1) % ID_LIMIT
        line = json.dumps({"id": self._ids, "cmd": cmd, "args": args}, separators=(",", ":"))
        if len(line) > LINE_LIMIT:
            raise HelperError("Request too large.")
        try:
            self._proc.stdin.write(line + "\n")
            self._proc.stdin.flush()
        except (OSError, ValueError):
            raise HelperError("The tile helper stopped.")
        return self._ids

    # --- protocol ----------------------------------------------------------------------
    def render(self, units, size=140, click=False):
        """`click`: the user asked for these, so slow units are drawn too."""
        request_id = self._send("render", {"units": list(units), "size": size, "click": bool(click)})
        with self._lock:
            self.inflight[request_id] = list(units)
        return request_id

    def cancel_units(self, units):
        """Cancel the requests that hold any of these units; returns every unit those requests held.
        The helper drops whole requests, so the caller asks again for what it still wants."""
        wanted = set(units)
        with self._lock:
            ids = [rid for rid, held in self.inflight.items() if wanted & set(held)]
            affected = [u for rid in ids for u in self.inflight[rid]]
        if ids:
            self._send("cancel", {"ids": ids})
        return affected

    def ping(self):
        return self._send("ping", {})

    def stop(self):
        if self.alive():
            try:
                self._send("stop", {})
            except HelperError:
                pass
        proc = self._proc
        if proc is not None:
            try:
                proc.stdin.close()
                proc.wait(timeout=5)
            except Exception:
                proc.kill()
                proc.wait()
            try:
                proc.stdout.close()
            except Exception:
                pass

    def take(self):
        """What arrived since the last call: (tiles, cancelled units). A tile is {hash, png, error, slow, ...}.
        A request the helper refused gives each of its units the helper's error word; units the helper
        was drawing when it ended come back as panic."""
        with self._lock:
            replies, self._results = self._results, []
            lost, self.lost = self.lost, []
        tiles, cancelled = [], []
        for reply in replies:
            with self._lock:
                held = self.inflight.pop(reply.get("id"), [])
            word = str(reply.get("error", ""))[:24] if reply.get("ok") is False or reply.get("error") else ""
            if reply.get("cancelled"):
                cancelled.extend(held)
            elif word and not reply.get("tiles"):
                self.last_error = tiles_module_error(word)
                tiles.extend({"hash": u, "error": word} for u in held)
            for tile in reply.get("tiles", []) or []:
                if isinstance(tile, dict):
                    tiles.append(tile)
        tiles.extend({"hash": h, "error": "panic"} for h in lost)
        return tiles, cancelled


def tiles_module_error(word):
    from . import tiles
    return tiles.error_text(word)

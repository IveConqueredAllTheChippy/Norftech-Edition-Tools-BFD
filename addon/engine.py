from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import platform
import shutil
import stat
import subprocess
from tempfile import TemporaryDirectory
from threading import Lock
import time

import bpy


ADDON = Path(__file__).resolve().parent
RELEASE = "the Norftech SDK zip"
_preference_check = None


class EngineError(RuntimeError):
    pass


def engine_path():
    arch = platform.machine().lower()
    if arch not in ("amd64", "x86_64"):
        raise EngineError(f"Unsupported processor architecture: {arch}")
    system = platform.system()
    filenames = {"Linux": "sdk-engine-linux-amd64", "Windows": "sdk-engine-windows-amd64.exe"}
    if system not in filenames:
        raise EngineError(f"Unsupported operating system: {system}")
    path = ADDON / "bin" / filenames[system]
    if not path.is_file():
        raise EngineError(f"Engine missing. Install {RELEASE}.")
    return path, system.lower()


def check_engine(make_executable=False, *, preferences=False):
    global _preference_check

    path, system = engine_path()
    pin = json.loads((ADDON / "engine-pin.json").read_text(encoding="utf-8"))
    expected = pin["sha256"][system]
    with path.open("rb") as binary:
        info = os.fstat(binary.fileno())
        identity = (path, expected, info.st_dev, info.st_ino, info.st_size,
                    info.st_mtime_ns, info.st_ctime_ns)
        if preferences and _preference_check is not None and _preference_check[0] == identity:
            digest = _preference_check[1]
        else:
            digest = hashlib.file_digest(binary, "sha256").hexdigest()
            if preferences:
                _preference_check = (identity, digest)
    if digest != expected:
        raise EngineError(f"Engine checksum does not match. Install {RELEASE}.")
    if make_executable and system == "linux":
        path.chmod(path.stat().st_mode | stat.S_IXUSR)
    return path


def staging_root():
    return Path(bpy.utils.extension_path_user(__package__, path="staging", create=True))


def clean_staging():
    threshold = time.time() - 24 * 60 * 60
    for path in staging_root().glob("norftech-*"):
        try:
            if not path.is_symlink() and path.is_dir() and path.stat().st_mtime < threshold:
                shutil.rmtree(path)
        except OSError:
            continue



def game_path(game):
    if not game:
        raise EngineError("Select your Helldivers 2 game folder.")
    path = Path(bpy.path.abspath(game)).expanduser().resolve()
    if not path.is_dir():
        raise EngineError("The selected path must be an existing game folder.")
    if not (path / "data").is_dir():
        raise EngineError("The selected folder is missing its data/ directory.")
    return path


def cache_root():
    return Path(bpy.utils.extension_path_user(__package__, path="indexes", create=True))


def process_args():
    options = {"text": True, "encoding": "utf-8", "errors": "replace"}
    if platform.system() == "Windows":
        options["creationflags"] = subprocess.CREATE_NO_WINDOW
    return options


def read_manifest(scratch, response):
    manifest = Path(response).resolve(strict=True)
    if manifest.parent.parent != Path(scratch).resolve() or manifest.name != "manifest.json":
        raise EngineError("Engine returned an unexpected manifest path")
    data = json.loads(manifest.read_text(encoding="utf-8"))
    for filename in ["model.glb", *(t["file"] for m in data.get("materials", []) for t in m["textures"])]:
        path = (manifest.parent / filename).resolve(strict=True)
        if not path.is_relative_to(manifest.parent) or not path.is_file():
            raise EngineError("Engine returned an unexpected staging path")
    return manifest.parent, data


class Command:
    """A cancellable subprocess owned by a single background request."""

    def __init__(self):
        self.lock = Lock()
        self.process = None
        self.cancelled = False

    def cancel(self):
        with self.lock:
            self.cancelled = True
            process = self.process
            if process and process.poll() is None:
                process.kill()
        if process:
            process.wait()

    def run(self, args):
        with self.lock:
            if self.cancelled:
                raise EngineError("Cancelled")
            self.process = subprocess.Popen(
                [str(check_engine(make_executable=True)), *map(str, args)],
                stdout=subprocess.PIPE, stderr=subprocess.PIPE, **process_args(),
            )
        stdout, stderr = self.process.communicate()
        if self.cancelled:
            raise EngineError("Cancelled")
        if self.process.returncode:
            lines = stderr.strip().splitlines()
            raise EngineError(lines[-1] if lines else "Engine exited unexpectedly")
        return stdout.strip()


class Bridge:
    def __init__(self):
        self.lock = Lock()
        self.process = None

    def stop(self):
        with self.lock:
            process, self.process = self.process, None
            if process and process.poll() is None:
                process.kill()
        if process:
            process.wait()
            for pipe in (process.stdin, process.stdout):
                pipe.close()

    def export(self, args, command):
        try:
            with self.lock:
                if command.cancelled:
                    raise EngineError("Cancelled")
                process = self.process
                if process is None or process.poll() is not None:
                    if process:
                        process.stdin.close()
                        process.stdout.close()
                    process = subprocess.Popen(
                        [str(check_engine(make_executable=True)), "serve", "--stdio"],
                        stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                        **process_args(),
                    )
                    self.process = process
                    try:
                        process.wait(timeout=0.1)
                    except subprocess.TimeoutExpired:
                        pass
                    else:
                        raise OSError("Persistent engine could not start")
        except OSError:
            self.stop()
            return command.run(["export-glb", *args])

        waiting = {"id": "export", "cmd": "export-glb", "args": list(map(str, args))}
        try:
            process.stdin.write(json.dumps(waiting) + "\n")
            process.stdin.flush()
            line = process.stdout.readline()
            if not line:
                raise EOFError()
            reply = json.loads(line)
            if reply.get("id") != waiting["id"] or not isinstance(reply.get("ok"), bool):
                raise ValueError("Invalid engine response")
        except (EOFError, OSError, ValueError) as error:
            self.stop()
            raise EngineError("The engine stopped. It may have run out of memory.") from error
        if not reply["ok"]:
            raise EngineError(reply.get("error", "Engine export failed"))
        return reply["manifest"]


bridge = Bridge()


def export_args(game, unit, scratch, fingerprint=None, archives=(), *, all_lod_levels=False):
    args = ["--game", game, "--unit", unit, "--out", scratch]
    if fingerprint:
        args.extend(["--fingerprint", fingerprint])
    if archives:
        args.extend(["--archives", ",".join(archives)])
    if all_lod_levels:
        args.append("--all-lod-levels")
    return args


@contextmanager
def stage_model(game, unit, *, all_lod_levels=False):
    game = game_path(game)
    with TemporaryDirectory(prefix="norftech-", dir=staging_root()) as scratch:
        response = Command().run(["export-glb", *export_args(game, unit, scratch, all_lod_levels=all_lod_levels)])
        yield read_manifest(scratch, response)

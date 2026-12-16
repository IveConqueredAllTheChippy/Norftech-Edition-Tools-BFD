"""A stand-in for `sdk-tiles serve --stdio`: answers render with a picture path, or a word set by the unit's last digit."""
import json
import sys

for line in sys.stdin:
    request = json.loads(line)
    cmd, args = request["cmd"], request["args"]
    if cmd == "stop":
        break
    if cmd == "ping":
        print(json.dumps({"id": request["id"], "ok": True, "version": "fake"}), flush=True)
    elif cmd == "cancel":
        print(json.dumps({"id": request["id"], "ok": True}), flush=True)
    elif args.get("units") == ["bad"]:
        print(json.dumps({"id": request["id"], "ok": False, "error": "bad-hash"}), flush=True)
    elif cmd == "render":
        tiles = []
        for h in args["units"]:
            if h.endswith("7"):
                tiles.append({"hash": h, "slow": True})
            elif h.endswith("9"):
                tiles.append({"hash": h, "error": "blank"})
            elif h.endswith("8"):
                sys.exit(3)           # dies while drawing
            else:
                tiles.append({"hash": h, "png": f"tiles/{h}.png", "ms_load": 1, "ms_draw": 1})
        print(json.dumps({"id": request["id"], "ok": True, "tiles": tiles}), flush=True)

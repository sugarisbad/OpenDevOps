"""CI-only synchronization. Never accept commands or credentials from the gate."""
import json
import os
import sys


def gate(plan):
    if os.getenv("OD_PANEL_REQUIRED") != "1":
        return
    print("OD_REQUEST", json.dumps(plan, separators=(",", ":")), flush=True)
    if sys.stdin.readline() != "authorized\n":
        raise RuntimeError("no independent platform approval")


def report(digest):
    if os.getenv("OD_PANEL_REQUIRED") == "1":
        print("OD_RESULT", digest, flush=True)
        if sys.stdin.readline() != "recorded\n":
            raise RuntimeError("read-back not recorded")

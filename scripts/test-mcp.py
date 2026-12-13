#!/usr/bin/env python3
"""Exercise the CLI's offline stdio server with the official MCP Python SDK."""

import argparse
import asyncio
import json
import os
from pathlib import Path
import re
import tempfile

from mcp import ClientSession, McpError, StdioServerParameters
from mcp.client.stdio import stdio_client


ROOT = Path(__file__).resolve().parents[1]
ROLLOUT = ["pods", "events", "releases"]
LINUX = ["disk", "pressure"]


def check_private(text):
    # Include nested JSON text and escaped Windows paths in the leak check.
    normalized = re.sub(r"[\\/]+", "/", text).lower()
    markers = (
        ROOT.as_posix().lower(), "examples/rollout", "examples/linux", "mcp-private-",
        "staging", "checkout", "pod-123", "crashloopbackoff", "oomkilled",
        "synthetic-private", "/dev/mapper", "/proc/pressure", "avg60=",
    )
    if any(marker in normalized for marker in markers):
        raise AssertionError("MCP exposed a private identifier, path or raw fixture data")


async def denied(session, tool, arguments):
    try:
        result = await session.call_tool(tool, arguments)
    except McpError as exc:
        check_private(exc.error.model_dump_json(by_alias=True))
        return
    check_private(result.model_dump_json(by_alias=True))
    if not result.isError:
        raise AssertionError(f"Expected {tool} call to be rejected")


async def inspect(session, role, checks, rules):
    result = await session.call_tool(f"inspect_{role}", {"checks": checks})
    check_private(result.model_dump_json(by_alias=True))
    if result.isError or len(result.content) != 1 or result.content[0].type != "text":
        raise AssertionError(f"Expected a single {role} text result")
    text = result.content[0].text
    if result.model_dump(by_alias=True, exclude_none=True) != {
        "isError": False, "content": [{"type": "text", "text": text}],
    }:
        raise AssertionError(f"Unexpected fields in {role} result")
    expected = {"role": role, "checks": checks, "rules": rules}
    if json.loads(text) != expected:
        raise AssertionError(f"Expected only the {role} checks and aggregate rule counts")


async def exercise(session, home):
    initialized = await session.initialize()
    check_private(initialized.model_dump_json(by_alias=True))
    if initialized.capabilities.tools is None:
        raise AssertionError("Server did not advertise tools")
    listing = await session.list_tools()
    check_private(listing.model_dump_json(by_alias=True))
    names = sorted(tool.name for tool in listing.tools)
    if listing.nextCursor or names != ["inspect_linux", "inspect_rollout"]:
        raise AssertionError("Expected exactly the Linux and rollout tools")

    await denied(session, "inspect_rollout", {"checks": ["pods"], "snapshots": home})
    await denied(session, "inspect_rollout", {"checks": ["disk"]})
    await denied(session, "inspect_linux", {"checks": ["pods"]})
    await denied(session, "inspect_unknown", {"checks": ["pods"]})

    await inspect(session, "rollout", ROLLOUT, {"POD001": 1, "POD003": 1, "HELM001": 1})
    await inspect(session, "linux", LINUX, {"LNX002": 1, "LNX003": 1})
    # Five of six checks spent across both roles. A rejected pair must not
    # consume the last check, which can still be spent on either role.
    await denied(session, "inspect_linux", {"checks": LINUX})
    await inspect(session, "linux", ["disk"], {"LNX002": 1})
    await denied(session, "inspect_rollout", {"checks": ["pods"]})
    await session.send_ping()


async def main(executable):
    with tempfile.TemporaryDirectory(prefix="mcp-private-") as home:
        server = StdioServerParameters(
            command=str(executable.resolve(strict=True)),
            args=[
                "mcp", "--serve", "--allow", ",".join(ROLLOUT + LINUX),
                "--snapshots", str(ROOT / "examples/rollout"), "--namespace", "staging",
                "--linux-snapshots", str(ROOT / "examples/linux/incident"), "--budget", "6",
            ],
            cwd=home,
            env={
                "HOME": home, "XDG_CONFIG_HOME": home, "APPDATA": home, "USERPROFILE": home,
                "KUBECONFIG": str(Path(home) / "kubeconfig"),
            },
        )
        with tempfile.TemporaryFile(mode="w+", encoding="utf-8", errors="replace") as stderr:
            async with asyncio.timeout(30), stdio_client(server, errlog=stderr) as (read, write):
                async with ClientSession(read, write) as session:
                    await exercise(session, home)
            stderr.seek(0)
            check_private(stderr.read())
    print("MCP stdio discovery, aggregate results, denials and shared budget passed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    binary = "opendevops.exe" if os.name == "nt" else "opendevops"
    parser.add_argument("executable", type=Path, nargs="?", default=ROOT / binary)
    asyncio.run(main(parser.parse_args().executable))

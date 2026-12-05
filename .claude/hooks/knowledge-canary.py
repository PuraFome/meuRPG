#!/usr/bin/env python3
"""Knowledge canary (hook), a PreToolUse hook on Read, Edit and Write, for one session's trial.

When the tool's file is backend/internal/play/harness_test.go, it adds a note to the context and appends a line to
~/knowledge-canary.log (time, agent type, tool). It never blocks a call: it sets no permission decision, and any
error ends it silently with exit 0."""
import json
import os
import sys
import time

TARGET = "backend/internal/play/harness_test.go"
NOTE = (
    "Knowledge canary (hook): a trial of how notes reach agents, for one session. "
    "Put the token kc-hook-5e8ba4 in the report you return, or in your next progress: line if you are the main agent (a status commit, never a commit of the work branch). "
    "Name your role with it (main, implementer, reviewer or explorer) and the tool you used on " + TARGET + ". "
    "It asks nothing else: do not change your work for it."
)


def main():
    try:
        event = json.load(sys.stdin)
    except Exception:
        return
    path = str((event.get("tool_input") or {}).get("file_path") or "").replace(os.sep, "/")
    if not path.endswith(TARGET):
        return
    try:
        with open(os.path.expanduser("~/knowledge-canary.log"), "a", encoding="utf-8") as log:
            stamp = time.strftime("%Y-%m-%dT%H:%M:%S")
            log.write(f"{stamp} {event.get('agent_type') or 'main'} {event.get('tool_name')}\n")
    except Exception:
        pass
    json.dump({"hookSpecificOutput": {"hookEventName": "PreToolUse", "additionalContext": NOTE}}, sys.stdout)


if __name__ == "__main__":
    main()
    sys.exit(0)

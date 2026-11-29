"""Portable paths and an explicit project identity."""
from __future__ import annotations

import json
import os
import re
import tempfile
from pathlib import Path


class ContractError(ValueError):
    pass


# The harnesses the Principal can choose for any team agent or thread, and the
# interfaces each one supports. This is the single list; nothing else repeats it.
HARNESSES = {"claude-code": ("tui", "chat"), "codex": ("tui", "chat"), "gemini": ("tui",), "muse": ("tui",)}
HARNESS_NAMES = {"claude-code": "Claude Code", "codex": "Codex", "gemini": "Gemini CLI", "muse": "Muse"}


def agent_choice(provider, mode, model=None):
    """Validate a harness, interface and optional model, returning the model or None.

    The model is passed to the harness unchanged at launch; an empty value
    keeps the harness's own default.
    """
    if provider not in HARNESSES:
        raise ContractError("Agent provider must be one of " + ", ".join(sorted(HARNESSES)))
    if mode not in {"tui", "chat"}:
        raise ContractError("Agent interface must be tui or chat")
    if mode not in HARNESSES[provider]:
        raise ContractError(f"{HARNESS_NAMES[provider]} team agents use the terminal interface (tui)")
    if model is None or (isinstance(model, str) and not model.strip()):
        return None
    if not isinstance(model, str) or len(model.strip()) > 200 or re.search(r"\s", model.strip()):
        raise ContractError("Model must be a model ID of up to 200 characters with no spaces")
    return model.strip()


def configured_memory_root():
    """Honor the inherited environment and fresh Windows user/system settings."""
    value = os.environ.get("LLMWIKI_MEMORY_ROOT", "").strip()
    if value:
        return value
    if os.name == "nt":
        import winreg
        for hive, key in ((winreg.HKEY_CURRENT_USER, "Environment"),
                          (winreg.HKEY_LOCAL_MACHINE, r"SYSTEM\CurrentControlSet\Control\Session Manager\Environment")):
            try:
                with winreg.OpenKey(hive, key) as handle:
                    value, _ = winreg.QueryValueEx(handle, "LLMWIKI_MEMORY_ROOT")
                if isinstance(value, str) and value.strip():
                    return winreg.ExpandEnvironmentStrings(value).strip()
            except OSError:
                continue
    return None


def identifier(value):
    if not isinstance(value, str) or not re.fullmatch(r"[a-z][a-z0-9_-]{0,63}", value):
        raise ContractError("IDs need 1..64 lowercase letters, digits, underscores or hyphens")
    return value


def text(value, name="text", limit=50000):
    if not isinstance(value, str) or not value.strip() or len(value) > limit:
        raise ContractError(f"{name} must contain 1..{limit} characters")
    return value


def atomic_json(path, value):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    descriptor, temporary = tempfile.mkstemp(dir=path.parent, prefix=".orchestrator-", suffix=".tmp")
    try:
        with os.fdopen(descriptor, "w", encoding="utf-8", newline="\n") as stream:
            json.dump(value, stream, indent=2, ensure_ascii=False)
            stream.write("\n")
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)

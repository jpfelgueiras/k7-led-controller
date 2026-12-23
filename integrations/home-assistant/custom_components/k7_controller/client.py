"""Authenticated Docker controller API. Never contact the lamp."""

import asyncio
import json
from datetime import datetime

import aiohttp
from homeassistant.exceptions import ConfigEntryAuthFailed, HomeAssistantError
from homeassistant.helpers.aiohttp_client import async_create_clientsession
from homeassistant.helpers.update_coordinator import UpdateFailed
from yarl import URL

COOKIE = "__Host-k7_session"
MODELS = {"k7mini": "K7 Mini", "k7pro": "K7 Pro"}
MAX_MASTER = 200
RESPONSE_ERRORS = (
    aiohttp.ClientError,
    TimeoutError,
    KeyError,
    ValueError,
    TypeError,
    RecursionError,
)


def origin(value: str) -> str:
    url = URL(value.strip())
    if (
        url.scheme != "https"
        or not url.host
        or url.raw_user is not None
        or url.raw_password is not None
        or url.raw_path != "/"
        or url.query_string
        or url.fragment
        or not url.port
    ):
        raise ValueError
    return str(url.origin())


def valid_master(value):
    return type(value) is int and 0 <= value <= MAX_MASTER


def snapshot(status, master, ramp):
    """Allowlist entity data. Never forward raw controller errors or secrets."""
    model = status["model"]["configured"]
    lamp = status["lamp"]
    automation = status["automation"]
    if not isinstance(lamp, dict):
        raise TypeError
    last = lamp.get("last_exchange_at")
    if last is not None:
        last = datetime.fromisoformat(last)
        if last.tzinfo is None:
            raise ValueError
    if (
        model not in MODELS
        or lamp["connection"] not in ("connected", "disconnected", "unknown")
        or not valid_master(master["value"])
        or not isinstance(automation["running"], bool)
        or not isinstance(automation["current_mode"], str)
    ):
        raise ValueError
    data = {
        "model": MODELS[model],
        "connectivity": lamp["connection"] == "connected",
        "last_exchange": last,
        "automation": automation["running"],
        "current_mode": automation["current_mode"],
        "master": master["value"],
    }
    if ramp is not None and "native_auto" in ramp:
        native = ramp["native_auto"]
        if not isinstance(native, bool):
            raise ValueError
        data.update(native_ramp=native, recovery=False, conflict=False, stopping=False)
        if native:
            if not isinstance(ramp["conflict"], str):
                raise ValueError
            data.update(
                recovery=ramp["recovery_pending"],
                conflict=bool(ramp["conflict"]),
                stopping=ramp["stopping"],
            )
            if not all(isinstance(data[k], bool) for k in ("recovery", "stopping")):
                raise ValueError
            for key in ("attempts", "temporary_hour", "pending_hour"):
                if key in ramp:
                    value = ramp[key]
                    if (
                        type(value) is not int
                        or value < 0
                        or (key != "attempts" and value > 23)
                    ):
                        raise ValueError
                    data[key] = value
    return data


class Controller:
    def __init__(self, hass, url, password):
        self.url = url
        self._password = password
        self._session = async_create_clientsession(
            hass, auto_cleanup=False, cookie_jar=aiohttp.DummyCookieJar()
        )
        self._lock = asyncio.Lock()
        self._cookie = self._csrf = None
        self._ramp = None

    def close(self):
        self._session.detach()

    async def _request(self, path, body=None):
        headers = {"Origin": self.url}
        cookies = {}
        login = path == "/auth/login"
        if not login:
            cookies[COOKIE] = self._cookie
            if body is not None:
                headers["X-CSRF-Token"] = self._csrf
        async with self._session.request(
            "GET" if body is None else "POST",
            self.url + path,
            headers=headers,
            cookies=cookies,
            json=body,
            allow_redirects=False,
            timeout=aiohttp.ClientTimeout(total=6),
        ) as response:
            if response.status == 401:
                self._cookie = self._csrf = None
                if login:
                    raise ConfigEntryAuthFailed("Controller credentials rejected")
                raise SessionExpired
            if response.status != 200:
                if body is not None and not login and 400 <= response.status < 500:
                    raise HomeAssistantError("Controller rejected master brightness")
                raise ValueError
            # Bound the decoded body too, including chunked responses.
            if response.content_type != "application/json":
                raise ValueError
            payload = bytearray()
            async for chunk in response.content.iter_chunked(8192):
                payload.extend(chunk)
                if len(payload) > 65536:
                    raise ValueError
            result = json.loads(payload)
            if not isinstance(result, dict):
                raise TypeError
            if login:
                cookie = response.cookies[COOKIE].value
                token = result["csrf_token"]
                if not cookie or not isinstance(token, str) or not token:
                    raise ValueError
                self._cookie, self._csrf = cookie, token
            return result

    async def _poll(self):
        if not self._cookie:
            await self._request("/auth/login", {"password": self._password})
        if self._ramp is None:
            info = await self._request("/api/capabilities")
            caps = info["capabilities"]
            if (
                info["platform"] != "docker_controller"
                or caps["controller_status"] is not True
            ):
                raise ValueError
            self._ramp = caps.get("smooth_ramp") is True
        status = await self._request("/api/controller/status")
        master = await self._request("/api/master")
        ramp = await self._request("/api/ramp/status") if self._ramp else None
        return snapshot(status, master, ramp)

    async def read(self):
        try:
            async with asyncio.timeout(18), self._lock:
                try:
                    return await self._poll()
                except SessionExpired:
                    return await self._poll()
        except SessionExpired:
            raise ConfigEntryAuthFailed("Controller session rejected") from None
        except RESPONSE_ERRORS:
            raise UpdateFailed("Cannot read K7 controller status") from None

    async def set_master(self, value):
        if not valid_master(value):
            raise HomeAssistantError("Expected an integer between 0 and 200")
        if self._lock.locked() or not self._cookie:
            raise HomeAssistantError("Controller busy or session unavailable")
        async with self._lock:
            try:
                reply = await self._request("/api/master", {"value": value})
                if not valid_master(reply["value"]) or reply["value"] != value:
                    raise ValueError
            except SessionExpired:
                raise HomeAssistantError(
                    "Session expired. Refresh before changing brightness"
                ) from None
            except RESPONSE_ERRORS:
                raise HomeAssistantError(
                    "Brightness change uncertain. Check controller settings before trying again"
                ) from None


class SessionExpired(Exception):
    """Only reads may renew and retry."""

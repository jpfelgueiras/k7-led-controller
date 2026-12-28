"""Authenticated Docker controller API. Never contact the lamp."""

import asyncio
import json
from datetime import UTC, datetime, timedelta
from time import monotonic
from zoneinfo import ZoneInfo

import aiohttp
from homeassistant.exceptions import ConfigEntryAuthFailed, HomeAssistantError
from homeassistant.helpers.aiohttp_client import async_create_clientsession
from homeassistant.helpers.update_coordinator import UpdateFailed
from yarl import URL

COOKIE = "__Host-k7_session"
MODELS = {"k7mini": "K7 Mini", "k7pro": "K7 Pro"}
CHANNELS = {
    "k7mini": ("white", "royal_blue", "blue"),
    "k7pro": ("white", "royal_blue", "green", "uv", "cyan", "red"),
}
MAX_MASTER = 200
FORECAST_SAMPLE_MINUTES = 15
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


def valid_percent(value):
    return type(value) is int and 0 <= value <= 100


def parse_instant(value):
    if not isinstance(value, str):
        raise TypeError
    result = datetime.fromisoformat(value)
    if result.tzinfo is None:
        raise ValueError
    return result


def channels_by_name(values, model):
    names = CHANNELS[model]
    if not isinstance(values, list):
        raise TypeError
    if len(values) < len(names):
        raise ValueError
    selected = values[: len(names)]
    if not all(type(value) is int for value in selected):
        raise TypeError
    if not all(valid_percent(value) for value in selected):
        raise ValueError
    return dict(zip(names, selected, strict=True))


def normalize_lunar_days(calendar):
    if not isinstance(calendar, dict):
        raise TypeError
    if not isinstance(calendar.get("days"), list):
        raise TypeError
    timezone_name = calendar.get("timezone")
    if not isinstance(timezone_name, str):
        raise TypeError
    if not timezone_name:
        raise ValueError
    ZoneInfo(timezone_name)
    days = []
    for row in calendar["days"]:
        if not isinstance(row, dict):
            raise TypeError
        if (
            not isinstance(row.get("date"), str)
            or not isinstance(row.get("phase"), str)
            or not isinstance(row.get("rise"), str)
            or not isinstance(row.get("set"), str)
            or not isinstance(row.get("darkness"), str)
            or not isinstance(row.get("windows"), list)
        ):
            raise TypeError
        if not valid_percent(row.get("illumination")) or not valid_percent(
            row.get("peak")
        ):
            raise ValueError
        if not all(isinstance(item, str) for item in row["windows"]):
            raise TypeError
        days.append(
            {
                "date": row["date"],
                "phase": row["phase"],
                "illumination": row["illumination"],
                "moonrise": row["rise"],
                "moonset": row["set"],
                "windows": row["windows"],
                "darkness": row["darkness"],
                "peak_intensity": row["peak"],
            }
        )
    if not days:
        raise ValueError
    return timezone_name, days


def normalize_daylight_plan(plan):
    if not isinstance(plan, dict):
        raise TypeError
    for key in ("sunrise", "sunset", "noon", "fallback"):
        if not isinstance(plan.get(key), str):
            raise TypeError
    for key in ("natural", "duration", "original"):
        value = plan.get(key)
        if type(value) is not int:
            raise TypeError
        if value < 0 or value > 1440:
            raise ValueError
    for key in ("limited", "capped"):
        if not isinstance(plan.get(key), bool):
            raise TypeError
    dose = plan.get("dose")
    if type(dose) not in (int, float):
        raise TypeError
    if dose < 0:
        raise ValueError
    return {
        "sunrise": plan["sunrise"],
        "sunset": plan["sunset"],
        "noon": plan["noon"],
        "photoperiod_minutes": plan["duration"],
        "natural_day_minutes": plan["natural"],
        "original_schedule_minutes": plan["original"],
        "limited": plan["limited"],
        "dose_percent": dose,
        "capped": plan["capped"],
        "fallback": plan["fallback"],
    }


def normalize_daily_forecast(forecast, model):
    if not isinstance(forecast, dict):
        raise TypeError
    start = parse_instant(forecast.get("start"))
    timezone_name = forecast.get("timezone")
    if not isinstance(timezone_name, str):
        raise TypeError
    if not timezone_name:
        raise ValueError
    local_zone = ZoneInfo(timezone_name)
    points = forecast.get("points")
    now = forecast.get("now")
    if (
        not isinstance(points, list)
        or not points
        or type(now) is not int
        or now < 0
        or now >= len(points)
        or forecast.get("device") != model
        or not isinstance(forecast.get("managed"), bool)
    ):
        raise ValueError

    current = channels_by_name(points[now], model)
    start_utc = start.astimezone(UTC)
    sample_indexes = list(range(0, len(points), FORECAST_SAMPLE_MINUTES))
    last_index = len(points) - 1
    if sample_indexes[-1] != last_index:
        sample_indexes.append(last_index)
    chart_points = []
    for index in sample_indexes:
        channels = channels_by_name(points[index], model)
        at = (start_utc + timedelta(minutes=index)).astimezone(local_zone)
        chart_points.append({"time": at.isoformat(), "channels": channels})

    events = forecast.get("events", [])
    if not isinstance(events, list):
        raise TypeError
    normalized_events = []
    for event in events:
        if (
            not isinstance(event, dict)
            or not isinstance(event.get("name"), str)
            or type(event.get("minute")) is not int
            or not 0 <= event["minute"] < len(points)
        ):
            raise ValueError
        at = (start_utc + timedelta(minutes=event["minute"])).astimezone(local_zone)
        normalized_events.append({"name": event["name"], "time": at.isoformat()})
    darkness = forecast.get("darkness", [])
    if not isinstance(darkness, list):
        raise TypeError
    return {
        "start": start.astimezone(local_zone),
        "timezone": timezone_name,
        "current": current,
        "points": chart_points,
        "events": normalized_events,
        "darkness": darkness,
        "managed": forecast["managed"],
        "override": forecast.get("override"),
        "fallback": forecast.get("fallback"),
    }


def snapshot(
    status,
    master,
    ramp,
    *,
    config=None,
    state=None,
    lunar=None,
    lunar_calendar=None,
    reef=None,
    seasonal=None,
    reef_forecast=None,
    daily_forecast=None,
    output=None,
):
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

    policy = config.get("output_policy") if isinstance(config, dict) else None
    data["output_policy_available"] = policy in ("native", "controller")
    if data["output_policy_available"]:
        data["output_policy"] = policy

    if isinstance(lunar, dict):
        enabled = lunar.get("enabled")
        active = lunar.get("active")
        dark_minutes = lunar.get("dark_minutes")
        phase = lunar.get("phase")
        illumination = lunar.get("illumination")
        if (
            isinstance(enabled, bool)
            and (active is None or isinstance(active, bool))
            and isinstance(lunar.get("astronomical"), bool)
            and isinstance(lunar.get("dark_start"), str)
            and type(dark_minutes) is int
            and 0 <= dark_minutes <= 1440
            and (phase is None or type(phase) in (int, float))
            and (illumination is None or valid_percent(illumination))
        ):
            data.update(
                lunar_enabled=enabled,
                lunar_active=active,
                lunar_phase=lunar.get("phase_name") or None,
                lunar_phase_fraction=phase,
                lunar_illumination=illumination,
                lunar_astronomical=lunar["astronomical"],
                lunar_dark_start=lunar["dark_start"],
                lunar_dark_minutes=dark_minutes,
                lunar_status_available=lunar.get("status_available") is True,
                lunar_clock_valid=lunar.get("clock_valid") is True,
            )
            if isinstance(lunar.get("max_intensity"), int):
                data["lunar_max_intensity"] = lunar["max_intensity"]

    if isinstance(lunar_calendar, dict):
        try:
            timezone_name, days = normalize_lunar_days(lunar_calendar)
        except RESPONSE_ERRORS:
            pass
        else:
            data.update(
                lunar_calendar_available=True,
                lunar_calendar_timezone=timezone_name,
                lunar_forecast_days=days,
                lunar_forecast_date=days[0]["date"],
            )

    if isinstance(reef, dict):
        reef_value = reef.get("reef")
        daylight = reef.get("daylight")
        if (
            isinstance(reef_value, dict)
            and isinstance(reef_value.get("site"), str)
            and isinstance(reef_value.get("timezone"), str)
            and isinstance(reef_value.get("alignment"), str)
            and type(reef_value.get("latitude")) in (int, float)
            and type(reef_value.get("longitude")) in (int, float)
            and isinstance(daylight, dict)
            and isinstance(daylight.get("enabled"), bool)
            and type(daylight.get("limit_minutes")) is int
            and isinstance(daylight.get("compensate"), bool)
        ):
            data.update(
                reef_site=reef_value["site"],
                reef_latitude=reef_value["latitude"],
                reef_longitude=reef_value["longitude"],
                reef_timezone=reef_value["timezone"],
                reef_alignment=reef_value["alignment"],
                reef_daylight_enabled=daylight["enabled"],
                reef_daylight_limit_minutes=daylight["limit_minutes"],
                reef_daylight_compensate=daylight["compensate"],
                reef_settings_available=True,
            )

    if isinstance(seasonal, dict):
        enabled = seasonal.get("enabled")
        maximum = seasonal.get("max_shift_minutes")
        current = seasonal.get("current_shift_minutes")
        if (
            isinstance(enabled, bool)
            and type(maximum) is int
            and 0 <= maximum <= 180
            and (current is None or type(current) is int)
        ):
            data.update(
                seasonal_shift_enabled=enabled,
                seasonal_shift_max_minutes=maximum,
                seasonal_shift_current_minutes=current,
                seasonal_status_available=seasonal.get("status_available") is not False,
            )

    if isinstance(reef_forecast, dict):
        try:
            today = normalize_daylight_plan(reef_forecast.get("today"))
            months = reef_forecast.get("months")
            if not isinstance(months, list) or len(months) != 12:
                raise ValueError
            months = [
                {"month": index + 1, **normalize_daylight_plan(plan)}
                for index, plan in enumerate(months)
            ]
            year = reef_forecast.get("year")
            timezone_name = reef_forecast.get("timezone")
            if type(year) is not int or not isinstance(timezone_name, str):
                raise ValueError
            ZoneInfo(timezone_name)
        except RESPONSE_ERRORS:
            pass
        else:
            data.update(
                reef_forecast_available=reef_forecast.get("status_available") is True,
                reef_forecast_year=year,
                reef_daylight_monthly_forecast=year,
                reef_forecast_timezone=timezone_name,
                reef_daylight_today=today,
                reef_daylight_months=months,
                reef_daylight_sunrise=today["sunrise"],
                reef_daylight_sunset=today["sunset"],
                reef_daylight_photoperiod_minutes=today["photoperiod_minutes"],
            )

    if isinstance(daily_forecast, dict):
        try:
            predicted = normalize_daily_forecast(daily_forecast, model)
        except RESPONSE_ERRORS:
            pass
        else:
            data.update(
                predicted_output_available=True,
                predicted_daily_output=predicted["start"],
                forecast_start=predicted["start"],
                forecast_timezone=predicted["timezone"],
                forecast_points=predicted["points"],
                forecast_events=predicted["events"],
                forecast_darkness=predicted["darkness"],
                forecast_managed=predicted["managed"],
                forecast_override=predicted["override"],
                forecast_fallback=predicted["fallback"],
            )
            for channel, value in predicted["current"].items():
                data[f"predicted_{channel}"] = value

    if isinstance(output, dict):
        try:
            has_target = output.get("has_target")
            has_sent = output.get("has_sent")
            attempt_status = output.get("attempt_status")
            if not isinstance(has_target, bool) or not isinstance(has_sent, bool):
                raise TypeError
            attempted = None
            attempted_at = None
            if has_sent:
                attempted = channels_by_name(output.get("sent"), model)
                attempted_at = parse_instant(output.get("last_attempt_at"))
            target = None
            if has_target:
                target = channels_by_name(output.get("target"), model)
        except RESPONSE_ERRORS:
            pass
        else:
            last_status = (
                "not_attempted"
                if not has_sent
                else (
                    attempt_status
                    if isinstance(attempt_status, str) and attempt_status
                    else "unknown"
                )
            )
            data.update(
                output_status_available=True,
                output_has_target=has_target,
                output_has_sent=has_sent,
                last_attempt_status=last_status,
                last_attempt_at=attempted_at,
                last_attempted_values=attempted,
                output_target_values=target,
                physical_output_known=output.get("actual_known") is True,
                output_acknowledged=output.get("acknowledged") is True,
                output_source=output.get("source")
                if isinstance(output.get("source"), str)
                else None,
                output_last_write_ok=output.get("last_write_ok") is True,
            )
            for channel in CHANNELS[model]:
                data[f"last_attempted_{channel}"] = (
                    None if attempted is None else attempted[channel]
                )
                data[f"target_{channel}"] = None if target is None else target[channel]

    if data["output_policy_available"] and "lunar_enabled" in data:
        data["native_auto_blocks_lunar"] = data["output_policy"] == "native" and (
            data["lunar_enabled"] or data.get("lunar_active") is True
        )
    else:
        data["native_auto_blocks_lunar"] = None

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
        self._forecast_cache = {}

    def close(self):
        self._session.detach()

    async def _request(self, path, body=None, *, optional=False):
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
                if optional:
                    return None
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

    async def _optional_request(self, path):
        try:
            return await self._request(path, optional=True)
        except SessionExpired:
            raise
        except RESPONSE_ERRORS:
            return None

    async def _cached_optional(self, path, ttl, signature):
        now = monotonic()
        cached = self._forecast_cache.get(path)
        if cached is not None and cached[0] > now and cached[1] == signature:
            return cached[2]
        result = await self._optional_request(path)
        usable = result is not None and not (
            isinstance(result, dict) and result.get("status_available") is False
        )
        lifetime = ttl if usable else min(ttl, 60)
        self._forecast_cache[path] = (now + lifetime, signature, result)
        return result

    @staticmethod
    def _signature(value):
        return json.dumps(value, sort_keys=True, separators=(",", ":"), default=str)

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
        (
            status,
            master,
            config,
            state,
            lunar,
            reef,
            seasonal,
            output,
        ) = await asyncio.gather(
            self._request("/api/controller/status"),
            self._request("/api/master"),
            self._optional_request("/api/config"),
            self._optional_request("/api/state"),
            self._optional_request("/api/lunar/status"),
            self._optional_request("/api/reef/status"),
            self._optional_request("/api/seasonal/status"),
            self._optional_request("/api/output/status"),
        )
        ramp = await self._optional_request("/api/ramp/status") if self._ramp else None

        state_signature = (
            {
                key: state.get(key)
                for key in (
                    "device",
                    "schedule",
                    "schedule_known",
                    "schedule_shift_minutes",
                )
            }
            if isinstance(state, dict)
            else None
        )
        reef_signature = (
            {
                key: reef.get(key)
                for key in ("reef", "daylight", "timezone", "shift", "fixed")
            }
            if isinstance(reef, dict)
            else None
        )
        seasonal_signature = (
            {key: seasonal.get(key) for key in ("enabled", "max_shift_minutes")}
            if isinstance(seasonal, dict)
            else None
        )
        source_signature = {
            "state": state_signature,
            "master": master,
            "reef": reef_signature,
            "seasonal": seasonal_signature,
            "lunar_settings": {
                key: lunar.get(key)
                for key in (
                    "enabled",
                    "astronomical",
                    "scale_elevation",
                    "dark_start",
                    "dark_minutes",
                    "start",
                    "end",
                    "clamp_start",
                    "clamp_end",
                    "max_intensity",
                    "day_threshold",
                    "track_moonrise",
                )
            }
            if isinstance(lunar, dict)
            else None,
        }
        signature = self._signature(source_signature)
        lunar_calendar, reef_forecast, daily_forecast = await asyncio.gather(
            self._cached_optional("/api/lunar/calendar", 3600, signature)
            if isinstance(lunar, dict) and lunar.get("astronomical") is True
            else asyncio.sleep(0, result=None),
            self._cached_optional(
                "/api/reef/forecast",
                3600,
                self._signature(
                    {
                        "state": state_signature,
                        "reef": reef_signature,
                        "seasonal": seasonal_signature,
                    }
                ),
            ),
            self._optional_request("/api/schedule/forecast"),
        )
        return snapshot(
            status,
            master,
            ramp,
            config=config,
            state=state,
            lunar=lunar,
            lunar_calendar=lunar_calendar,
            reef=reef,
            seasonal=seasonal,
            reef_forecast=reef_forecast,
            daily_forecast=daily_forecast,
            output=output,
        )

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

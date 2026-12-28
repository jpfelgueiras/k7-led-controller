"""Home Assistant lifecycle with a loopback-only HTTPS controller."""

import ssl
from datetime import timedelta
from types import SimpleNamespace
from unittest.mock import patch

import pytest
import trustme
from aiohttp import web
from custom_components.k7_controller import DOMAIN
from custom_components.k7_controller.client import normalize_daily_forecast, origin
from homeassistant.config_entries import ConfigEntryState
from homeassistant.exceptions import HomeAssistantError
from homeassistant.helpers import entity_registry as er
from homeassistant.util import dt as dt_util
from pytest_homeassistant_custom_component.common import async_fire_time_changed

pytestmark = pytest.mark.usefixtures("enable_custom_integrations", "socket_enabled")


@pytest.fixture
async def sim(aiohttp_server):
    ca = trustme.CA()
    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ca.issue_cert("127.0.0.1").configure_cert(tls)
    client = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    ca.configure_trust(client)
    s = SimpleNamespace(
        password="secret-reef",
        session=0,
        offline=False,
        model="k7mini",
        connection="connected",
        master=88,
        ramp={"native_auto": False},
        smooth=True,
        writes=[],
        error=None,
        requests=[],
        redirect=False,
        policy="controller",
        unsupported=set(),
        lunar={
            "enabled": True,
            "active": False,
            "astronomical": True,
            "phase": 0.5,
            "phase_name": "Full Moon",
            "illumination": 100,
            "dark_start": "22:00",
            "dark_minutes": 360,
            "status_available": True,
            "clock_valid": True,
            "max_intensity": 3,
            "day_threshold": 8,
            "track_moonrise": True,
        },
    )

    plan = {
        "sunrise": "06:30",
        "sunset": "18:45",
        "noon": "12:37",
        "natural": 735,
        "duration": 735,
        "original": 720,
        "limited": False,
        "dose": 100,
        "capped": False,
        "fallback": "",
    }
    s.daily_forecast = {
        "start": "2026-03-28T00:00:00+00:00",
        "timezone": "Europe/Lisbon",
        "device": "k7mini",
        "managed": True,
        "now": 1,
        "points": [[0, 0, 0, 0, 0, 0] for _ in range(30)],
        "events": [
            {"name": "sunrise", "minute": 15},
            {"name": "moonrise", "minute": 20},
        ],
        "darkness": [[1320, 360]],
    }
    s.daily_forecast["points"][1] = [5, 12, 0, 0, 0, 0]
    s.lunar_calendar = {
        "timezone": "Europe/Lisbon",
        "days": [
            {
                "date": f"2026-03-{day:02d}",
                "phase": "Full Moon",
                "illumination": 100,
                "rise": "19:30",
                "set": "06:30",
                "windows": ["21:00–02:00"],
                "darkness": "22:00–04:00",
                "peak": 3,
            }
            for day in range(1, 31)
        ],
    }
    s.reef = {
        "reef": {
            "site": "custom",
            "latitude": 38.7,
            "longitude": -9.1,
            "timezone": "Europe/Lisbon",
            "alignment": "realtime",
        },
        "daylight": {"enabled": True, "limit_minutes": 120, "compensate": False},
        "timezone": "Europe/Lisbon",
        "shift": 0,
        "fixed": True,
    }
    s.seasonal = {
        "enabled": True,
        "max_shift_minutes": 45,
        "current_shift_minutes": 15,
        "status_available": True,
        "clock_valid": True,
    }
    s.reef_forecast = {
        "status_available": True,
        "clock_valid": True,
        "year": 2026,
        "timezone": "Europe/Lisbon",
        "today": plan,
        "months": [plan.copy() for _ in range(12)],
    }
    s.output = {
        "source": "auto",
        "has_target": True,
        "target": [5, 12, 0, 0, 0, 0],
        "has_sent": False,
        "sent": [0, 0, 0, 0, 0, 0],
        "last_attempt_at": None,
        "attempt_status": "not_attempted",
        "actual_known": False,
        "acknowledged": False,
        "last_write_ok": False,
    }
    s.state = {
        "device": "k7mini",
        "schedule_known": True,
        "schedule_shift_minutes": 0,
        "schedule": [],
    }

    async def handle(req):
        s.requests.append((req.method, req.path))
        assert req.headers["Origin"] == s.url
        if s.offline:
            return web.Response(status=503)
        if req.path == "/auth/login":
            assert req.method == "POST"
            if s.redirect:
                raise web.HTTPTemporaryRedirect("/unsafe")
            if await req.json() != {"password": s.password}:
                return web.Response(status=401)
            s.session += 1
            resp = web.json_response(
                {"ok": True, "csrf_token": f"csrf-secret-{s.session}"}
            )
            resp.set_cookie(
                "__Host-k7_session",
                f"cookie-secret-{s.session}",
                secure=True,
                httponly=True,
            )
            return resp
        if req.cookies.get("__Host-k7_session") != f"cookie-secret-{s.session}":
            return web.Response(status=401)
        if req.path in s.unsupported:
            return web.Response(status=404)
        if req.method == "POST":
            assert req.path == "/api/master"
            assert req.headers["X-CSRF-Token"] == f"csrf-secret-{s.session}"
            value = (await req.json())["value"]
            s.writes.append(value)
            if isinstance(s.error, int):
                return web.Response(status=s.error, text=s.password)
            s.master = value
            if s.error == "drop":
                req.transport.close()
        if req.path == "/api/master":
            return web.json_response({"value": s.master})
        if req.path == "/api/capabilities":
            return web.json_response(
                {
                    "platform": "docker_controller",
                    "capabilities": {
                        "controller_status": True,
                        "smooth_ramp": s.smooth,
                    },
                }
            )
        if req.path == "/api/controller/status":
            return web.json_response(
                {
                    "model": {"configured": s.model},
                    "lamp": {
                        "connection": s.connection,
                        "last_exchange_at": "2026-01-01T10:00:00Z",
                    },
                    "automation": {"running": True, "current_mode": "schedule"},
                }
            )
        if req.path == "/api/config":
            return web.json_response({"device": s.model, "output_policy": s.policy})
        if req.path == "/api/state":
            return web.json_response(s.state)
        if req.path == "/api/lunar/status":
            return web.json_response(s.lunar)
        if req.path == "/api/lunar/calendar":
            return web.json_response(s.lunar_calendar)
        if req.path == "/api/reef/status":
            return web.json_response(s.reef)
        if req.path == "/api/seasonal/status":
            return web.json_response(s.seasonal)
        if req.path == "/api/reef/forecast":
            return web.json_response(s.reef_forecast)
        if req.path == "/api/schedule/forecast":
            return web.json_response(s.daily_forecast)
        if req.path == "/api/output/status":
            return web.json_response(s.output)
        assert req.path == "/api/ramp/status"
        return web.json_response(s.ramp)

    app = web.Application()
    app.router.add_route("*", "/{path:.*}", handle)
    server = await aiohttp_server(app, ssl=tls)
    s.url = f"https://127.0.0.1:{server.port}"
    with patch(
        "homeassistant.helpers.aiohttp_client.ssl_util.client_context",
        return_value=client,
    ):
        yield s


async def setup(hass, s):
    result = await hass.config_entries.flow.async_init(
        DOMAIN,
        context={"source": "user"},
        data={"url": s.url + "/", "password": s.password},
    )
    assert result["type"] == "create_entry", result
    await hass.async_block_till_done()
    entry = result["result"]
    assert entry.state == ConfigEntryState.LOADED
    assert entry.unique_id == s.url
    return entry


async def test_monitor(hass, sim, entity_registry, device_registry, caplog):
    sim.output.update(
        has_sent=True,
        sent=[7, 12, 0, 0, 0, 0],
        last_attempt_at="2026-03-01T10:01:00Z",
        attempt_status="sent_unacknowledged",
    )
    entry = await setup(hass, sim)
    device = device_registry.async_get_device(identifiers={(DOMAIN, sim.url)})
    assert device.model == "K7 Mini"
    state = hass.states.get
    lamp = "binary_sensor.k7_mini_lamp_connectivity"
    assert state(lamp).state == "on"
    assert (
        state("sensor.k7_mini_last_successful_communication").state
        == "2026-01-01T10:00:00+00:00"
    )
    assert (
        state("binary_sensor.k7_mini_automation_running").attributes["current_mode"]
        == "schedule"
    )
    assert state("sensor.k7_mini_configured_master_brightness").state == "88"
    assert state("sensor.k7_mini_output_policy").state == "controller"
    attempt = state("sensor.k7_mini_last_output_attempt")
    assert attempt.state == "sent_unacknowledged"
    assert attempt.attributes["last_attempt_at"] == dt_util.parse_datetime(
        "2026-03-01T10:01:00+00:00"
    )
    assert attempt.attributes["output_acknowledged"] is False
    assert attempt.attributes["physical_output_known"] is False
    assert state("sensor.k7_mini_last_attempted_royal_blue").state == "12"
    assert state("binary_sensor.k7_mini_lunar_enabled").state == "on"
    assert state("binary_sensor.k7_mini_lunar_active").state == "off"
    assert (
        state("binary_sensor.k7_mini_native_auto_blocks_lunar_commands").state == "off"
    )
    assert state("sensor.k7_mini_lunar_phase").state == "Full Moon"
    assert state("sensor.k7_mini_lunar_illumination").state == "100"
    dark = state("sensor.k7_mini_configured_lunar_dark_period")
    assert dark.state == "22:00"
    assert dark.attributes["lunar_dark_minutes"] == 360
    assert (
        "does not guarantee physical lamp darkness" in dark.attributes["darkness_scope"]
    )
    lunar_calendar = state("sensor.k7_mini_lunar_forecast_starting_date")
    assert lunar_calendar.state == "2026-03-01"
    assert len(lunar_calendar.attributes["lunar_forecast_days"]) == 30
    reef = state("sensor.k7_mini_selected_reef")
    assert reef.state == "custom"
    assert reef.attributes["reef_timezone"] == "Europe/Lisbon"
    assert state("binary_sensor.k7_mini_reef_daylight_enabled").state == "on"
    assert state("binary_sensor.k7_mini_fixed_seasonal_shift_enabled").state == "on"
    assert state("sensor.k7_mini_current_seasonal_shift").state == "15"
    assert state("sensor.k7_mini_reef_daylight_sunrise").state == "06:30"
    assert state("sensor.k7_mini_reef_daylight_sunset").state == "18:45"
    assert state("sensor.k7_mini_reef_photoperiod").state == "735"
    monthly = state("sensor.k7_mini_monthly_reef_daylight_forecast")
    assert monthly.state == "2026"
    assert len(monthly.attributes["reef_daylight_months"]) == 12
    assert monthly.attributes["reef_daylight_months"][0]["month"] == 1
    assert monthly.attributes["reef_daylight_months"][-1]["month"] == 12
    predicted = state("sensor.k7_mini_predicted_daily_output")
    assert predicted.state == "2026-03-28T00:00:00+00:00"
    assert len(predicted.attributes["forecast_points"]) == 3
    assert predicted.attributes["forecast_points"][1]["channels"]["royal_blue"] == 0
    assert "not measured lamp output" in predicted.attributes["forecast_note"]
    assert state("sensor.k7_mini_predicted_white_target").state == "5"
    assert state("sensor.k7_mini_predicted_royal_blue_target").state == "12"
    assert state("sensor.k7_mini_last_attempted_white").state == "7"
    assert state("number.k7_mini_set_master_brightness") is None
    duplicate = await hass.config_entries.flow.async_init(
        DOMAIN, context={"source": "user"}, data=entry.data.copy()
    )
    assert duplicate["reason"] == "already_configured"
    refresh = entry.runtime_data.async_refresh
    sim.requests.clear()
    sim.connection = "disconnected"
    sim.ramp = {
        "native_auto": True,
        "stopping": True,
        "recovery_pending": True,
        "attempts": 2,
        "temporary_hour": 0,
        "pending_hour": 23,
        "conflict": sim.password,
    }
    await refresh()
    paths = {path for method, path in sim.requests if method == "GET"}
    assert {
        "/api/controller/status",
        "/api/master",
        "/api/config",
        "/api/state",
        "/api/lunar/status",
        "/api/reef/status",
        "/api/seasonal/status",
        "/api/output/status",
        "/api/schedule/forecast",
        "/api/ramp/status",
    } <= paths
    assert state(lamp).state == "off"
    native = "binary_sensor.k7_mini_native_ramp"
    assert state(native).attributes["temporary_hour"] == 0
    assert (
        state(native + "_recovery_pending").state
        == state(native + "_conflict").state
        == "on"
    )
    assert sim.password not in str(hass.states.async_all())
    sim.offline = True
    await refresh()
    assert state(lamp).state == state(native).state == "unavailable"
    sim.offline = False
    sim.connection = "connected"
    sim.ramp = {"native_auto": False}
    async_fire_time_changed(hass, dt_util.utcnow() + timedelta(seconds=31))
    await hass.async_block_till_done(wait_background_tasks=True)
    assert state(lamp).state == "on"
    assert (
        state(native + "_conflict").state
        == state(native + "_recovery_pending").state
        == "off"
    )
    assert "temporary_hour" not in state(native).attributes
    uid = entity_registry.async_get(lamp).unique_id
    assert await hass.config_entries.async_reload(entry.entry_id)
    assert entity_registry.async_get(lamp).unique_id == uid
    assert not sim.writes
    assert sim.password not in caplog.text


async def test_native_auto_blocks_enabled_inactive_lunar_without_sending(hass, sim):
    entry = await setup(hass, sim)
    sim.policy = "native"
    sim.lunar["enabled"] = True
    sim.lunar["active"] = False
    sim.output["has_sent"] = False
    sim.output["last_attempt_at"] = None
    await entry.runtime_data.async_refresh()

    state = hass.states.get
    assert (
        state("binary_sensor.k7_mini_native_auto_blocks_lunar_commands").state == "on"
    )
    assert state("binary_sensor.k7_mini_lunar_active").state == "off"
    assert state("sensor.k7_mini_output_policy").state == "native"
    assert state("sensor.k7_mini_last_output_attempt").state == "not_attempted"
    assert state("sensor.k7_mini_last_attempted_royal_blue").state == "unknown"
    assert not sim.writes
    assert not any(
        method == "POST" and path.startswith("/api/") for method, path in sim.requests
    )


async def test_optional_forecasts_can_be_unavailable_and_recover(hass, sim):
    sim.unsupported.update(
        {
            "/api/lunar/calendar",
            "/api/reef/forecast",
            "/api/schedule/forecast",
            "/api/output/status",
            "/api/config",
        }
    )
    entry = await setup(hass, sim)
    state = hass.states.get
    assert state("binary_sensor.k7_mini_lamp_connectivity").state == "on"
    assert state("sensor.k7_mini_configured_master_brightness").state == "88"
    assert state("sensor.k7_mini_lunar_forecast_starting_date").state == "unavailable"
    assert state("sensor.k7_mini_monthly_reef_daylight_forecast").state == "unavailable"
    assert state("sensor.k7_mini_predicted_daily_output").state == "unavailable"
    assert state("sensor.k7_mini_output_policy").state == "unavailable"
    assert (
        state("binary_sensor.k7_mini_native_auto_blocks_lunar_commands").state
        == "unavailable"
    )

    sim.unsupported.clear()
    entry.runtime_data.client._forecast_cache.clear()
    await entry.runtime_data.async_refresh()
    assert state("sensor.k7_mini_lunar_forecast_starting_date").state == "2026-03-01"
    assert state("sensor.k7_mini_monthly_reef_daylight_forecast").state == "2026"
    assert state("sensor.k7_mini_predicted_daily_output").state != "unavailable"
    assert state("binary_sensor.k7_mini_lamp_connectivity").state == "on"
    assert not sim.writes


def test_daily_forecast_uses_aquarium_dst_elapsed_minutes():
    normalized = normalize_daily_forecast(
        {
            "start": "2026-03-29T00:00:00+00:00",
            "timezone": "Europe/Lisbon",
            "device": "k7mini",
            "managed": False,
            "now": 60,
            "points": [[0, 0, 0, 0, 0, 0] for _ in range(1380)],
            "events": [{"name": "moonrise", "minute": 60}],
            "darkness": [[1320, 360]],
        },
        "k7mini",
    )
    assert normalized["current"]["royal_blue"] == 0
    assert normalized["events"][0]["time"] == "2026-03-29T02:00:00+01:00"
    assert normalized["points"][4]["time"] == "2026-03-29T02:00:00+01:00"


async def test_authentication(hass, sim, caplog):
    flow = hass.config_entries.flow
    result = await flow.async_init(DOMAIN, context={"source": "user"})
    assert result["step_id"] == "user"

    async def submit(url, password):
        return await flow.async_configure(
            result["flow_id"], {"url": url, "password": password}
        )

    assert (await submit("http://reef", "wrong"))["errors"] == {"url": "invalid_url"}
    assert (await submit(sim.url, "wrong"))["errors"] == {"base": "invalid_auth"}
    sim.redirect = True
    assert (await submit(sim.url, sim.password))["errors"] == {"base": "cannot_connect"}
    assert all(path == "/auth/login" for _, path in sim.requests)
    sim.redirect = False
    entry = (await submit(sim.url, sim.password))["result"]
    await hass.async_block_till_done()
    sim.session += 1
    await entry.runtime_data.async_refresh()
    assert entry.runtime_data.last_update_success
    sim.password = "replacement-secret"
    sim.session += 1
    await entry.runtime_data.async_refresh()
    await hass.async_block_till_done()
    (reauth,) = flow.async_progress_by_handler(DOMAIN)
    assert reauth["step_id"] == "reauth_confirm"
    done = await flow.async_configure(reauth["flow_id"], {"password": sim.password})
    assert done["reason"] == "reauth_successful"
    await hass.async_block_till_done()
    assert entry.state == ConfigEntryState.LOADED
    assert entry.data["password"] == sim.password
    assert not sim.writes
    for secret in ("secret-reef", "replacement-secret", "cookie-secret", "csrf-secret"):
        assert secret not in caplog.text


async def test_opt_in(hass, sim, entity_registry, caplog):
    sim.model = "k7pro"
    sim.smooth = False
    entry = await setup(hass, sim)
    assert not any(path == "/api/ramp/status" for _, path in sim.requests)
    number = "number.k7_pro_set_master_brightness"
    assert (
        entity_registry.async_get(number).disabled_by
        == er.RegistryEntryDisabler.INTEGRATION
    )
    entity_registry.async_update_entity(number, disabled_by=None)
    await hass.config_entries.async_reload(entry.entry_id)
    assert hass.states.get(number).state == "88"

    async def change(value):
        await hass.services.async_call(
            "number", "set_value", {"entity_id": number, "value": value}, blocking=True
        )

    for value in (1.5, -1, 201):
        with pytest.raises(HomeAssistantError):
            await change(value)
    assert not sim.writes
    await change(200)
    assert hass.states.get(number).state == "200"
    for error, msg in [
        (403, "rejected"),
        (500, "uncertain"),
        ("drop", "uncertain"),
        (401, "expired"),
    ]:
        sim.error = error
        before = len(sim.writes)
        with pytest.raises(HomeAssistantError, match=msg):
            await change(0)
        assert len(sim.writes) == before + 1
        if error == "drop":
            assert hass.states.get(number).state == "200"
        await entry.runtime_data.async_refresh()
        assert len(sim.writes) == before + 1
    assert hass.states.get(number).state == "0"
    assert sim.password not in caplog.text


def test_origin():
    assert origin("https://REEF:443/") == "https://reef"
    for url in (
        "http://reef",
        "https://user:pass@reef",
        "https://reef/api",
        "https://reef?token=oops",
        "https://reef#part",
    ):
        with pytest.raises(ValueError):
            origin(url)


async def test_untrusted_certificate(hass, sim):
    untrusted = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    with patch(
        "homeassistant.helpers.aiohttp_client.ssl_util.client_context",
        return_value=untrusted,
    ):
        result = await hass.config_entries.flow.async_init(
            DOMAIN,
            context={"source": "user"},
            data={"url": sim.url, "password": sim.password},
        )
    assert result["errors"] == {"base": "cannot_connect"}
    assert not sim.requests


async def test_malformed_data(hass, sim):
    entry = await setup(hass, sim)
    refresh = entry.runtime_data.async_refresh
    for invalid in (201, True, 55.5, "x" * 70000):
        sim.master = invalid
        await refresh()
        assert not entry.runtime_data.last_update_success
    sim.master = 100
    sim.ramp = {"native_auto": True}
    await refresh()
    assert not entry.runtime_data.last_update_success
    sim.ramp = {"native_auto": False}
    await refresh()
    assert entry.runtime_data.last_update_success
    assert not sim.writes

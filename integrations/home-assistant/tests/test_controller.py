"""Home Assistant lifecycle with a loopback-only HTTPS controller."""

import ssl
from datetime import timedelta
from types import SimpleNamespace
from unittest.mock import patch

import pytest
import trustme
from aiohttp import web
from homeassistant.config_entries import ConfigEntryState
from homeassistant.exceptions import HomeAssistantError
from homeassistant.helpers import entity_registry as er
from homeassistant.util import dt as dt_util
from pytest_homeassistant_custom_component.common import async_fire_time_changed

from custom_components.k7_controller import DOMAIN
from custom_components.k7_controller.client import origin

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
    )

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
    assert sim.requests == [
        ("GET", "/api/" + p) for p in ("controller/status", "master", "ramp/status")
    ]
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

"""UI setup and password replacement."""

import voluptuous as vol
from homeassistant.config_entries import ConfigFlow
from homeassistant.const import CONF_PASSWORD, CONF_URL
from homeassistant.exceptions import ConfigEntryAuthFailed
from homeassistant.helpers import selector
from homeassistant.helpers.update_coordinator import UpdateFailed

from . import DOMAIN
from .client import Controller, origin


class K7ConfigFlow(ConfigFlow, domain=DOMAIN):
    async def async_step_user(self, user_input=None):
        return await self._form("user", user_input)

    async def async_step_reauth(self, entry_data):
        return await self.async_step_reauth_confirm()

    async def async_step_reauth_confirm(self, user_input=None):
        return await self._form("reauth_confirm", user_input)

    async def _form(self, step, user_input):
        errors = {}
        schema = {}
        entry = self._get_reauth_entry() if step == "reauth_confirm" else None
        if entry is None:
            schema[vol.Required(CONF_URL)] = str
        schema[vol.Required(CONF_PASSWORD)] = selector.TextSelector(
            selector.TextSelectorConfig(type=selector.TextSelectorType.PASSWORD)
        )
        if user_input is not None:
            try:
                url = entry.data[CONF_URL] if entry else origin(user_input[CONF_URL])
            except ValueError:
                errors[CONF_URL] = "invalid_url"
            else:
                if not entry:
                    await self.async_set_unique_id(url)
                    self._abort_if_unique_id_configured()
                data = {CONF_URL: url, CONF_PASSWORD: user_input[CONF_PASSWORD]}
                client = Controller(self.hass, **data)
                try:
                    state = await client.read()
                except ConfigEntryAuthFailed:
                    errors["base"] = "invalid_auth"
                except UpdateFailed:
                    errors["base"] = "cannot_connect"
                else:
                    if entry:
                        return self.async_update_reload_and_abort(entry, data=data)
                    return self.async_create_entry(title=state["model"], data=data)
                finally:
                    client.close()
        return self.async_show_form(
            step_id=step, data_schema=vol.Schema(schema), errors=errors
        )

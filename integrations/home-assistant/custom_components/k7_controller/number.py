"""Explicit opt-in controller setting. Only report polled values."""

from homeassistant.components.number import NumberEntity, NumberMode
from homeassistant.const import PERCENTAGE
from homeassistant.exceptions import HomeAssistantError

from . import K7Entity
from .client import MAX_MASTER


async def async_setup_entry(hass, entry, async_add_entities):
    async_add_entities(
        [Master(entry.runtime_data, "set_master", "Set master brightness")]
    )


class Master(K7Entity, NumberEntity):
    _attr_entity_registry_enabled_default = False
    _attr_native_min_value = 0
    _attr_native_max_value = MAX_MASTER
    _attr_native_step = 1
    _attr_native_unit_of_measurement = PERCENTAGE
    _attr_mode = NumberMode.BOX

    @property
    def native_value(self):
        return self.coordinator.data["master"]

    async def async_set_native_value(self, value):
        if not self.available or not float(value).is_integer():
            raise HomeAssistantError("Requires available controller and whole percent")
        await self.coordinator.client.set_master(int(value))
        await self.coordinator.async_request_refresh()

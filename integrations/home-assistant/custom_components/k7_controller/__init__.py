"""One shared poll per K7 controller."""

import logging
from datetime import timedelta

from homeassistant.const import Platform
from homeassistant.helpers.device_registry import DeviceInfo
from homeassistant.helpers.update_coordinator import (
    CoordinatorEntity,
    DataUpdateCoordinator,
)

from .client import Controller

DOMAIN = "k7_controller"
PLATFORMS = [Platform.BINARY_SENSOR, Platform.SENSOR, Platform.NUMBER]


class K7Coordinator(DataUpdateCoordinator[dict]):
    def __init__(self, hass, entry):
        self.client = Controller(hass, **entry.data)
        entry.async_on_unload(self.client.close)
        super().__init__(
            hass,
            logging.getLogger(__name__),
            name=DOMAIN,
            config_entry=entry,
            update_interval=timedelta(seconds=30),
            update_method=self.client.read,
            always_update=False,
        )


async def async_setup_entry(hass, entry):
    coordinator = K7Coordinator(hass, entry)
    await coordinator.async_config_entry_first_refresh()
    entry.runtime_data = coordinator
    await hass.config_entries.async_forward_entry_setups(entry, PLATFORMS)
    return True


async def async_unload_entry(hass, entry):
    return await hass.config_entries.async_unload_platforms(entry, PLATFORMS)


class K7Entity(CoordinatorEntity[K7Coordinator]):
    _attr_has_entity_name = True

    def __init__(self, coordinator, key, name):
        super().__init__(coordinator)
        entry = coordinator.config_entry
        self.key = key
        self._attr_name = name
        self._attr_unique_id = f"{entry.unique_id}_{key}"
        self._attr_device_info = DeviceInfo(
            identifiers={(DOMAIN, entry.unique_id)},
            name=entry.title,
            manufacturer="NooPsyche",
            model=coordinator.data["model"],
            configuration_url=entry.unique_id,
        )

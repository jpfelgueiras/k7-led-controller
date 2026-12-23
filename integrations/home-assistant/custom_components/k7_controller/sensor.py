"""Read-only controller values."""

from homeassistant.components.sensor import SensorDeviceClass, SensorEntity
from homeassistant.const import PERCENTAGE

from . import K7Entity


async def async_setup_entry(hass, entry, async_add_entities):
    coordinator = entry.runtime_data
    async_add_entities(
        [
            K7Sensor(
                coordinator,
                "last_exchange",
                "Last successful communication",
                SensorDeviceClass.TIMESTAMP,
                None,
            ),
            K7Sensor(
                coordinator, "master", "Configured master brightness", None, PERCENTAGE
            ),
        ]
    )


class K7Sensor(K7Entity, SensorEntity):
    def __init__(self, coordinator, key, name, device_class, unit):
        super().__init__(coordinator, key, name)
        self._attr_device_class = device_class
        self._attr_native_unit_of_measurement = unit

    @property
    def native_value(self):
        return self.coordinator.data[self.key]

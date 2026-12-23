"""Lamp connectivity, automation and native recovery alerts."""

from homeassistant.components.binary_sensor import (
    BinarySensorDeviceClass,
    BinarySensorEntity,
)

from . import K7Entity

ENTITIES = (
    ("connectivity", "Lamp connectivity", BinarySensorDeviceClass.CONNECTIVITY, ()),
    (
        "automation",
        "Automation running",
        BinarySensorDeviceClass.RUNNING,
        ("current_mode",),
    ),
    (
        "native_ramp",
        "Native ramp",
        None,
        ("attempts", "temporary_hour", "pending_hour", "stopping"),
    ),
    ("recovery", "Native ramp recovery pending", BinarySensorDeviceClass.PROBLEM, ()),
    ("conflict", "Native ramp conflict", BinarySensorDeviceClass.PROBLEM, ()),
)


async def async_setup_entry(hass, entry, async_add_entities):
    coordinator = entry.runtime_data
    async_add_entities(
        K7Binary(coordinator, *spec) for spec in ENTITIES if spec[0] in coordinator.data
    )


class K7Binary(K7Entity, BinarySensorEntity):
    def __init__(self, coordinator, key, name, device_class, attributes):
        super().__init__(coordinator, key, name)
        self._attr_device_class = device_class
        self._attributes = attributes

    @property
    def available(self):
        return super().available and self.key in self.coordinator.data

    @property
    def is_on(self):
        return self.coordinator.data.get(self.key)

    @property
    def extra_state_attributes(self):
        data = self.coordinator.data
        return {key: data[key] for key in self._attributes if key in data}

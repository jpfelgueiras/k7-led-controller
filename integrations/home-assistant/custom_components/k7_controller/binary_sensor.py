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
    ("lunar_enabled", "Lunar enabled", None, ("lunar_astronomical",)),
    (
        "lunar_active",
        "Lunar active",
        BinarySensorDeviceClass.RUNNING,
        ("lunar_status_available",),
    ),
    (
        "native_auto_blocks_lunar",
        "Native Auto blocks Lunar commands",
        BinarySensorDeviceClass.PROBLEM,
        ("output_policy", "lunar_enabled", "lunar_active"),
    ),
    (
        "reef_daylight_enabled",
        "Reef Daylight enabled",
        None,
        ("reef_daylight_limit_minutes", "reef_daylight_compensate"),
    ),
    (
        "seasonal_shift_enabled",
        "Fixed Seasonal Shift enabled",
        None,
        ("seasonal_shift_current_minutes", "seasonal_shift_max_minutes"),
    ),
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
        return (
            super().available
            and self.key in self.coordinator.data
            and self.coordinator.data[self.key] is not None
        )

    @property
    def is_on(self):
        return self.coordinator.data.get(self.key)

    @property
    def extra_state_attributes(self):
        data = self.coordinator.data
        return {key: data[key] for key in self._attributes if key in data}

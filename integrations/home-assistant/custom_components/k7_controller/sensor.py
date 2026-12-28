"""Read-only controller values."""

from homeassistant.components.sensor import SensorDeviceClass, SensorEntity
from homeassistant.const import PERCENTAGE

from . import K7Entity
from .client import CHANNELS


async def async_setup_entry(hass, entry, async_add_entities):
    coordinator = entry.runtime_data
    model = next(
        (
            key
            for key, label in (("k7mini", "K7 Mini"), ("k7pro", "K7 Pro"))
            if label == coordinator.data["model"]
        ),
        "k7pro",
    )
    entities = [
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
        K7Sensor(coordinator, "output_policy", "Output policy"),
        K7Sensor(
            coordinator,
            "last_attempt_status",
            "Last output attempt",
            attributes=(
                "last_attempt_at",
                "output_has_sent",
                "physical_output_known",
                "output_acknowledged",
            ),
        ),
        K7Sensor(
            coordinator,
            "lunar_phase",
            "Lunar phase",
            attributes=(
                "lunar_phase_fraction",
                "lunar_status_available",
                "lunar_clock_valid",
            ),
        ),
        K7Sensor(
            coordinator,
            "lunar_illumination",
            "Lunar illumination",
            unit=PERCENTAGE,
            attributes=("lunar_phase", "lunar_status_available"),
        ),
        K7Sensor(
            coordinator,
            "lunar_dark_start",
            "Configured Lunar dark period",
            attributes=("lunar_dark_minutes", "lunar_astronomical", "darkness_scope"),
        ),
        K7Sensor(
            coordinator,
            "lunar_forecast_date",
            "Lunar forecast starting date",
            attributes=("lunar_forecast_timezone", "lunar_forecast_days"),
        ),
        K7Sensor(
            coordinator,
            "reef_site",
            "Selected reef",
            attributes=(
                "reef_latitude",
                "reef_longitude",
                "reef_timezone",
                "reef_alignment",
            ),
        ),
        K7Sensor(
            coordinator,
            "seasonal_shift_current_minutes",
            "Current Seasonal Shift",
            unit="min",
            attributes=("seasonal_shift_enabled", "seasonal_shift_max_minutes"),
        ),
        K7Sensor(
            coordinator,
            "reef_daylight_sunrise",
            "Reef daylight sunrise",
            attributes=("reef_forecast_timezone", "reef_daylight_today"),
        ),
        K7Sensor(
            coordinator,
            "reef_daylight_sunset",
            "Reef daylight sunset",
            attributes=("reef_forecast_timezone", "reef_daylight_today"),
        ),
        K7Sensor(
            coordinator,
            "reef_daylight_photoperiod_minutes",
            "Reef photoperiod",
            unit="min",
            attributes=("reef_forecast_timezone", "reef_daylight_today"),
        ),
        K7Sensor(
            coordinator,
            "reef_daylight_monthly_forecast",
            "Monthly reef daylight forecast",
            attributes=(
                "reef_forecast_timezone",
                "reef_daylight_months",
                "reef_daylight_today",
            ),
        ),
        K7Sensor(
            coordinator,
            "predicted_daily_output",
            "Predicted daily output",
            SensorDeviceClass.TIMESTAMP,
            attributes=(
                "forecast_timezone",
                "forecast_points",
                "forecast_events",
                "forecast_darkness",
                "forecast_managed",
                "forecast_override",
                "forecast_fallback",
                "output_policy",
                "native_auto_blocks_lunar",
                "physical_output_known",
                "forecast_note",
            ),
        ),
    ]
    for channel in CHANNELS[model]:
        label = channel.replace("_", " ").title()
        entities.extend(
            (
                K7Sensor(
                    coordinator,
                    f"target_{channel}",
                    f"Predicted {label} target",
                    unit=PERCENTAGE,
                    attributes=(
                        "output_policy",
                        "native_auto_blocks_lunar",
                        "physical_output_known",
                    ),
                ),
                K7Sensor(
                    coordinator,
                    f"last_attempted_{channel}",
                    f"Last attempted {label}",
                    unit=PERCENTAGE,
                    attributes=(
                        "last_attempt_status",
                        "last_attempt_at",
                        "physical_output_known",
                    ),
                ),
            )
        )
    async_add_entities(entities)


class K7Sensor(K7Entity, SensorEntity):
    def __init__(
        self, coordinator, key, name, device_class=None, unit=None, attributes=()
    ):
        super().__init__(coordinator, key, name)
        self._attr_device_class = device_class
        self._attr_native_unit_of_measurement = unit
        self._attributes = attributes

    @property
    def available(self):
        return super().available and self.key in self.coordinator.data

    @property
    def native_value(self):
        return self.coordinator.data[self.key]

    @property
    def extra_state_attributes(self):
        data = self.coordinator.data
        attributes = {key: data[key] for key in self._attributes if key in data}
        if self.key == "lunar_dark_start":
            attributes["darkness_scope"] = (
                "Suppresses predicted lunar contribution only; does not guarantee physical lamp darkness"
            )
        if self.key == "predicted_daily_output":
            attributes["forecast_note"] = (
                "Predicted schedule target including modeled reef daylight and Lunar effects; not measured lamp output"
            )
        return attributes or None

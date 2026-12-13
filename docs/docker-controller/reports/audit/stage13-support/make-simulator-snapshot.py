#!/usr/bin/env python3
"""Emit a D1/D3-only controller.json seed for a disposable RC3 guest."""

import argparse
import json


def channels(text):
    values = [int(value) for value in text.split(",")]
    if len(values) != 6 or any(value < 0 or value > 100 for value in values):
        raise argparse.ArgumentTypeError("six comma-separated channel values in 0..100 are required")
    return values


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--before", required=True, type=channels)
    parser.add_argument("--after", type=channels)
    parser.add_argument("--transition-hour", type=int, choices=range(24))
    parser.add_argument("--timezone", default="Europe/Lisbon")
    args = parser.parse_args()
    if (args.after is None) != (args.transition_hour is None):
        parser.error("--after and --transition-hour must be supplied together")

    schedule = []
    for hour in range(24):
        row = args.after if args.after is not None and hour == args.transition_hour else args.before
        schedule.append({"minute_of_day": hour * 60, "channels": row})

    snapshot = {
        "schema_version": 1,
        "schedule_known": True,
        "manual_channels": [0, 0, 0, 0, 0, 0],
        "config": {
            "device": "k7pro",
            "schedule": schedule,
            "schedule_shift_minutes": 0,
            "master_brightness": 100,
            "channel_limits": [100, 100, 100, 100, 100, 100],
            "channel_visibility": [True, True, True, True, True, True],
            "timezone": args.timezone,
            "lunar": {"enabled": False, "start": "18:30", "end": "06:30", "clamp_start": "18:00", "clamp_end": "08:00", "max_intensity": 15, "day_threshold": 2, "track_moonrise": False},
            "siesta": {"enabled": False, "start": "13:00", "duration": 90, "intensity": 25},
            "acclimation": {"enabled": False, "start_percent": 70, "duration_days": 21, "start_epoch": 0},
            "seasonal": {"enabled": False, "max_shift_minutes": 60},
            "timed_modes": {"feed_duration": 15, "feed_intensity": 80, "maintenance_duration": 30, "maintenance_intensity": 70},
        },
        "runtime": {},
        "profiles": {},
    }
    print(json.dumps(snapshot, separators=(",", ":"), sort_keys=True))


if __name__ == "__main__":
    main()

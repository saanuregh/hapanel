"""A made-up Home Assistant dashboard for screenshot.rs: every card kind and weather sky.

Made up so it can live in the repository; screens.py writes it before each render. Its times are
around NOW, the moment screens.py freezes the clock at, so the pictures do not change from run to
run.
"""

import json
import pathlib
from datetime import UTC, datetime, timedelta

NOW = datetime(2026, 11, 25, 13, 0, tzinfo=UTC)

# One weather card per sky the card draws, on a page of their own.
SKIES = [
    "sunny",
    "cloudy",
    "fog",
    "rainy",
    "pouring",
    "snowy",
    "lightning-rainy",
    "windy",
]


def sky_entity(condition):
    return "weather." + condition.replace("-", "_")


config = {
    "views": [
        {
            "type": "sections",
            "title": "Home",
            "max_columns": 4,
            "sections": [
                {
                    "type": "grid",
                    "cards": [
                        {
                            "type": "heading",
                            "heading": "Today",
                            "heading_style": "title",
                        },
                        {
                            "type": "weather-forecast",
                            "entity": "weather.home",
                            "show_forecast": True,
                            "forecast_type": "daily",
                            "grid_options": {"columns": 12},
                        },
                        {
                            "type": "clock",
                            "clock_size": "medium",
                            "show_seconds": True,
                            "grid_options": {"columns": 6},
                        },
                        {
                            "type": "clock",
                            "clock_style": "analog",
                            "clock_size": "small",
                            "analog_options": {"ticks": "quarter", "border": True},
                            "grid_options": {"columns": 6},
                        },
                    ],
                },
                {
                    "type": "grid",
                    "cards": [
                        {"type": "heading", "heading": "Lights"},
                        {
                            "type": "tile",
                            "entity": "light.lamp",
                            "grid_options": {"columns": 6},
                        },
                        {
                            "type": "tile",
                            "entity": "light.ceiling",
                            "grid_options": {"columns": 6},
                        },
                        {
                            "type": "tile",
                            "entity": "fan.office",
                            "grid_options": {"columns": 6},
                        },
                        {
                            "type": "tile",
                            "entity": "switch.kettle",
                            "vertical": True,
                            "grid_options": {"columns": 6},
                        },
                        {
                            "type": "tile",
                            "entity": "sensor.temperature",
                            "features": [{"type": "trend-graph"}],
                            "grid_options": {"columns": 12},
                        },
                    ],
                },
                {
                    "type": "grid",
                    "cards": [
                        {"type": "heading", "heading": "Energy"},
                        {
                            "type": "distribution",
                            "entities": [
                                {"entity": "sensor.heating", "name": "Heating"},
                                {"entity": "sensor.kitchen", "name": "Kitchen"},
                                {"entity": "sensor.office", "name": "Office"},
                            ],
                            "grid_options": {"columns": 12},
                        },
                    ],
                },
            ],
        },
        {
            "type": "sections",
            "title": "Media",
            "max_columns": 4,
            "sections": [
                {
                    "type": "grid",
                    "cards": [
                        {
                            "type": "media-control",
                            "entity": "media_player.speaker",
                            "grid_options": {"columns": 12},
                        },
                        {
                            "type": "media-control",
                            "entity": "media_player.tv",
                            "grid_options": {"columns": 12},
                        },
                        {
                            "type": "calendar",
                            "entities": ["calendar.family", "calendar.work"],
                            "grid_options": {"columns": 12},
                        },
                        {
                            "type": "todo-list",
                            "entity": "todo.shopping",
                            "grid_options": {"columns": 12},
                        },
                    ],
                },
            ],
        },
        {
            "type": "sections",
            "title": "Skies",
            "max_columns": 4,
            "sections": [
                {
                    "type": "grid",
                    "cards": [
                        {
                            "type": "weather-forecast",
                            "entity": sky_entity(condition),
                            "grid_options": {"columns": 6},
                        }
                        for condition in SKIES
                    ],
                },
            ],
        },
        {
            "type": "sections",
            "title": "Office",
            "max_columns": 4,
            "sections": [
                {
                    "type": "grid",
                    "cards": [
                        {
                            "type": "grid",
                            "title": "Office",
                            "cards": [
                                {"type": "tile", "entity": "sensor.office_power"},
                                {"type": "tile", "entity": "light.desk"},
                                {"type": "tile", "entity": "sensor.office_humidity"},
                                {"type": "tile", "entity": "binary_sensor.window"},
                            ],
                            "grid_options": {"columns": 12},
                        },
                    ],
                },
            ],
        },
    ]
}


def state(entity_id, value, ago_minutes=30, **attributes):
    changed = (NOW - timedelta(minutes=ago_minutes)).isoformat()
    return {
        "entity_id": entity_id,
        "state": value,
        "attributes": attributes,
        "last_changed": changed,
        "last_updated": changed,
    }


states = [
    state(
        "weather.home",
        "partlycloudy",
        friendly_name="Home",
        temperature=11.4,
        temperature_unit="°C",
        humidity=81,
        wind_speed=14,
        wind_speed_unit="km/h",
    ),
    *[
        state(
            sky_entity(condition),
            condition,
            friendly_name=condition.capitalize(),
            temperature=7,
            temperature_unit="°C",
            humidity=90,
        )
        for condition in SKIES
    ],
    state(
        "light.lamp",
        "on",
        friendly_name="Lamp",
        brightness=180,
        color_mode="hs",
        hs_color=[30, 60],
        supported_color_modes=["hs"],
    ),
    state(
        "light.ceiling",
        "off",
        friendly_name="Ceiling",
        supported_color_modes=["brightness"],
    ),
    state(
        "light.desk",
        "on",
        friendly_name="Desk",
        brightness=90,
        supported_color_modes=["brightness"],
    ),
    state(
        "fan.office",
        "on",
        friendly_name="Office fan",
        percentage=66,
        percentage_step=33.3,
        preset_modes=["auto", "sleep"],
        preset_mode="auto",
    ),
    state("switch.kettle", "off", friendly_name="Kettle"),
    state(
        "sensor.temperature",
        "21.3",
        friendly_name="Living temperature",
        unit_of_measurement="°C",
        device_class="temperature",
        state_class="measurement",
    ),
    state(
        "sensor.heating",
        "1.4",
        friendly_name="Heating",
        unit_of_measurement="kW",
        device_class="power",
    ),
    state(
        "sensor.kitchen",
        "0.6",
        friendly_name="Kitchen",
        unit_of_measurement="kW",
        device_class="power",
    ),
    state(
        "sensor.office",
        "0.3",
        friendly_name="Office",
        unit_of_measurement="kW",
        device_class="power",
    ),
    state(
        "sensor.office_power",
        "212",
        friendly_name="Office power",
        unit_of_measurement="W",
        device_class="power",
        state_class="measurement",
    ),
    state(
        "sensor.office_humidity",
        "48",
        friendly_name="Humidity",
        unit_of_measurement="%",
        device_class="humidity",
    ),
    state("binary_sensor.window", "off", friendly_name="Window", device_class="window"),
    state(
        "media_player.speaker",
        "playing",
        friendly_name="Speaker",
        media_title="A long song title",
        media_artist="Some Artist",
        media_duration=240,
        media_position=96,
        media_position_updated_at=NOW.isoformat(),
        supported_features=152463,
    ),
    state("media_player.tv", "off", friendly_name="TV"),
    state("calendar.family", "off", friendly_name="Family"),
    state("calendar.work", "off", friendly_name="Work"),
    state("todo.shopping", "2", friendly_name="Shopping", supported_features=15),
]

history = {}
for entity_id, base, swing in [
    ("sensor.temperature", 21, 2),
    ("sensor.office_power", 200, 80),
    ("sensor.office_humidity", 48, 6),
]:
    history[entity_id] = [
        {
            "s": str(round(base + swing * ((i * 7) % 11 - 5) / 5, 1)),
            "lu": (NOW - timedelta(hours=24) + timedelta(minutes=30 * i)).timestamp(),
        }
        for i in range(48)
    ]
for entity_id in ["light.lamp", "fan.office", "switch.kettle"]:
    history[entity_id] = [
        {"s": s, "lu": (NOW - timedelta(hours=h)).timestamp()}
        for s, h in [("off", 24), ("on", 18), ("off", 15), ("on", 3)]
    ]
history["switch.kettle"][-1]["s"] = "off"

conditions = [
    "rainy",
    "cloudy",
    "sunny",
    "partlycloudy",
    "pouring",
    "snowy",
    "lightning-rainy",
]
daily = [
    {
        "datetime": (NOW.replace(hour=0) + timedelta(days=d)).isoformat(),
        "condition": conditions[d % 7],
        "temperature": 9 + d,
        "templow": 3 + d % 3,
        "precipitation_probability": 10 * d,
    }
    for d in range(7)
]
hourly = [
    {
        "datetime": (NOW + timedelta(hours=h)).isoformat(),
        "condition": conditions[h % 4],
        "temperature": 10 + (h % 12) / 2,
        "precipitation_probability": (h * 13) % 100,
        "is_daytime": 7 <= (13 + h) % 24 < 17,
    }
    for h in range(48)
]
forecasts = {
    "weather.home": {
        "daily": {"type": "daily", "forecast": daily},
        "hourly": {"type": "hourly", "forecast": hourly},
    },
    # A narrow card with today's chance of rain.
    sky_entity("rainy"): {
        "daily": {
            "type": "daily",
            "forecast": [
                {**day, "condition": "rainy", "precipitation_probability": 80}
                for day in daily
            ],
        }
    },
}

lists = {
    "calendar.family": {
        "events": [
            {
                "summary": "Dentist",
                "start": (NOW + timedelta(hours=2)).isoformat(),
                "end": (NOW + timedelta(hours=3)).isoformat(),
            },
            {"summary": "Birthday", "start": "2026-11-28", "end": "2026-11-29"},
        ]
    },
    "calendar.work": {
        "events": [
            {
                "summary": "Planning",
                "start": (NOW + timedelta(days=1, hours=-3)).isoformat(),
                "end": (NOW + timedelta(days=1, hours=-2)).isoformat(),
            }
        ]
    },
    "todo.shopping": {
        "items": [
            {"uid": "1", "summary": "Milk", "status": "needs_action"},
            {
                "uid": "2",
                "summary": "Bread",
                "status": "needs_action",
                "due": "2026-11-24",
            },
            {"uid": "3", "summary": "Eggs", "status": "completed"},
        ]
    },
}


def write(out: pathlib.Path) -> None:
    """Writes the fixture's files, in the layout screenshot.rs reads, into `out`."""
    out.mkdir(parents=True, exist_ok=True)
    for name, value in [
        ("config", config),
        ("states", states),
        ("history", history),
        ("forecasts", forecasts),
        ("lists", lists),
    ]:
        (out / f"{name}.json").write_text(json.dumps(value, indent=1))

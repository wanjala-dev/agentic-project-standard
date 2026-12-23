"""Settings from the environment, read once at startup (listed in .env.example)."""

import os
from dataclasses import dataclass, field


@dataclass(frozen=True)
class Settings:
    app_env: str = field(default_factory=lambda: os.environ.get("APP_ENV", "local"))
    database_url: str = field(default_factory=lambda: os.environ.get("DATABASE_URL", ""))
    log_level: str = field(default_factory=lambda: os.environ.get("LOG_LEVEL", "INFO"))

"""Dev: the shared, deployed pre-production environment. Production settings and safeguards, with
more verbose logging. Anything that must differ from prod here gets a comment saying why."""

import os

from config.logs import logging_config
from config.settings.prod import *  # noqa: F403

LOGGING = logging_config(os.environ.get("LOG_LEVEL", "DEBUG"))

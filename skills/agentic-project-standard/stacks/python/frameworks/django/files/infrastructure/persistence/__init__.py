"""ORM models, one Django app per module: infrastructure/persistence/<module>/ (models.py, migrations/).

The app's label is the module's name. Every folder here with an apps.py is installed automatically
(config/settings/base.py). Only components/<module>/infrastructure/ may import its module's models; other
modules reference them by string ("<module>.<Model>") in foreign keys, never by import.
"""

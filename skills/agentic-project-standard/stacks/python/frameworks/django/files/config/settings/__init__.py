"""Settings, one module per environment, chosen with DJANGO_SETTINGS_MODULE:

base    everything shared; reads the environment; no environment branching
local   a developer machine (manage.py default)
test    the test suite (pytest-django)
dev     the shared pre-production environment
prod    production (the image's default)
"""

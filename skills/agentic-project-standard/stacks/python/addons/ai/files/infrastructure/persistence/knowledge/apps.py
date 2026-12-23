from django.apps import AppConfig


class KnowledgeConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "infrastructure.persistence.knowledge"
    label = "knowledge"
    verbose_name = "Knowledge"

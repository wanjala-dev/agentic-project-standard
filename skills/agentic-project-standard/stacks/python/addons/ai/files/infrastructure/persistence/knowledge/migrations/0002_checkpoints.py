"""The answer workflow's checkpoint tables (LangGraph's Postgres saver), created here so the schema changes
only through migrations, never when the app starts. Non-atomic: the saver's setup runs its own steps,
some of which can't run inside a transaction."""

from django.db import migrations
from django.db.backends.base.schema import BaseDatabaseSchemaEditor
from django.db.migrations.state import StateApps

CHECKPOINT_TABLES = ("checkpoint_writes", "checkpoint_blobs", "checkpoints", "checkpoint_migrations")


def _conninfo(schema_editor: BaseDatabaseSchemaEditor) -> str:
    from psycopg.conninfo import make_conninfo

    s = schema_editor.connection.settings_dict
    parts = {"host": s.get("HOST"), "port": s.get("PORT"), "dbname": s.get("NAME"), "user": s.get("USER"),
             "password": s.get("PASSWORD")}
    return make_conninfo(**{k: str(v) for k, v in parts.items() if v})


def create(apps: StateApps, schema_editor: BaseDatabaseSchemaEditor) -> None:
    import psycopg
    from langgraph.checkpoint.postgres import PostgresSaver
    from psycopg.rows import dict_row

    with psycopg.connect(_conninfo(schema_editor), autocommit=True, prepare_threshold=0, row_factory=dict_row) as conn:
        PostgresSaver(conn).setup()


def drop(apps: StateApps, schema_editor: BaseDatabaseSchemaEditor) -> None:
    for table in CHECKPOINT_TABLES:
        schema_editor.execute(f'DROP TABLE IF EXISTS "{table}"')


class Migration(migrations.Migration):
    atomic = False
    dependencies = [("knowledge", "0001_initial")]
    operations = [migrations.RunPython(create, drop)]

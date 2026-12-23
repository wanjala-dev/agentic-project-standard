"""With the postgres add-on, /readyz fails while the database is unreachable."""

from config.app import create_app
from config.settings import Settings


def test_readiness_fails_without_a_reachable_database():
    unreachable = Settings(database_url="postgresql://nobody@127.0.0.1:1/none")
    assert create_app(unreachable).test_client().get("/readyz").status_code == 503


def test_no_database_check_without_a_database_url():
    assert create_app(Settings(database_url="")).test_client().get("/readyz").status_code == 200

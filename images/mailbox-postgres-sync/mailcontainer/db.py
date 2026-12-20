"""Postgres: the connection (libpq's PG* variables), the wake-up channels, sync_state."""

import json

import psycopg
from psycopg.rows import dict_row

OUTBOX = "n8n_workshop_mail_outbox"
SYNC = "n8n_workshop_mail_sync"


def connect(**kwargs):
    return psycopg.connect(autocommit=True, row_factory=dict_row, application_name="mail-container", **kwargs)


def listen(conn):
    for channel in (OUTBOX, SYNC):
        conn.execute(f"LISTEN {channel}")


def wake(conn, **payload):
    """Ask the running service for work, e.g. wake(conn, action='sync', source='watcher')."""
    conn.execute("SELECT pg_notify(%s, %s)", (SYNC, json.dumps(payload)))


# The steps whose errors sync_state keeps, one at a time, as "<step>: <error>". kp mailbox status shows only an
# error that still holds: a step that goes well again takes its own away (clear_error; Frank, 20 Dec 2026: an
# old "Last error" stayed after the sync worked). A failed sync stays until a sync goes well: another step's
# error does not take its place, so kp up and kp mailbox status name why the mailbox does not sync.
MBSYNC, OUTBOX, CHANGES, INDEX, TEST_MAIL = "mbsync", "outbox", "changes", "index", "deliver_test"


def note_run(conn, ok, error=None):
    """A sync that ended; last_run_at equals last_ok_at or last_error_at, which kp up reads."""
    if ok:
        conn.execute("UPDATE n8n_workshop_mail.sync_state SET last_run_at = now(), last_ok_at = now()")
        clear_error(conn, MBSYNC)
    else:
        conn.execute("""UPDATE n8n_workshop_mail.sync_state
                           SET last_run_at = now(), last_error = %s, last_error_at = now()""",
                     (f"{MBSYNC}: {error}"[:4000],))


def note_error(conn, step, error):
    conn.execute("""UPDATE n8n_workshop_mail.sync_state SET last_error = %s, last_error_at = now()
                     WHERE last_error IS NULL OR NOT starts_with(last_error, %s)""",
                 (f"{step}: {error}"[:4000], f"{MBSYNC}:"))


def clear_error(conn, step):
    conn.execute("""UPDATE n8n_workshop_mail.sync_state SET last_error = NULL, last_error_at = NULL
                     WHERE starts_with(last_error, %s)""", (f"{step}:",))


def last_sync(conn):
    """The last sync, for kp up (mailctl status --json; Frank, 20 Dec 2026: kp up said "Mail is running" while
    mbsync failed): its age in seconds by PostgreSQL's clock (None: there was none), whether it went well, and
    the first line of its error."""
    return sync_summary(conn.execute("""SELECT extract(epoch FROM now() - last_run_at)::float8 AS age,
                                               last_run_at = last_ok_at AS ok, last_error
                                          FROM n8n_workshop_mail.sync_state""").fetchone())


def sync_summary(row):
    if not row or row["age"] is None:
        return {"age": None, "ok": False, "error": ""}
    if row["ok"]:
        return {"age": row["age"], "ok": True, "error": ""}
    error = row["last_error"] or ""
    if not error.startswith(f"{MBSYNC}:"):   # an older image let another step's error take its place
        error = f"{MBSYNC}: failed"
    return {"age": row["age"], "ok": False, "error": error.splitlines()[0]}

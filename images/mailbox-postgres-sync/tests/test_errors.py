"""kp mailbox status shows only an error that still holds: a step that went well takes its own error away,
never another step's. Run at the image's build."""

import unittest

from mailcontainer import db


class FakeConn:
    def __init__(self):
        self.sql = []

    def execute(self, query, params=()):
        self.sql.append((" ".join(query.split()), params))


CLEAR = "UPDATE n8n_workshop_mail.sync_state SET last_error = NULL, last_error_at = NULL WHERE starts_with(last_error, %s)"


class Errors(unittest.TestCase):
    def test_a_good_sync_takes_away_an_mbsync_error(self):
        conn = FakeConn()
        db.note_run(conn, True)
        self.assertEqual(conn.sql[-1], (CLEAR, ("mbsync:",)))

    def test_a_failed_sync_takes_away_nothing(self):
        conn = FakeConn()
        db.note_run(conn, False, "mbsync: Cannot open config file")
        self.assertEqual(len(conn.sql), 1)
        self.assertNotIn("NULL", conn.sql[0][0])
        self.assertEqual(conn.sql[0][1], ("mbsync: Cannot open config file",))

    def test_clear_names_its_step(self):
        conn = FakeConn()
        db.clear_error(conn, "outbox:")
        self.assertEqual(conn.sql, [(CLEAR, ("outbox:",))])


if __name__ == "__main__":
    unittest.main()

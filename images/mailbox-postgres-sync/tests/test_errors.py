"""kp mailbox status shows only an error that still holds: a step that went well takes its own error away,
never another step's, and a failed sync stays until a sync goes well. Run at the image's build."""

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
        db.note_run(conn, False, "Cannot open config file")
        self.assertEqual(len(conn.sql), 1)
        self.assertNotIn("NULL", conn.sql[0][0])
        self.assertEqual(conn.sql[0][1], ("mbsync: Cannot open config file",))

    def test_another_step_leaves_a_failed_sync(self):
        conn = FakeConn()
        db.note_error(conn, db.OUTBOX, "no SMTP connection")
        query, params = conn.sql[0]
        self.assertIn("WHERE last_error IS NULL OR NOT starts_with(last_error, %s)", query)
        self.assertEqual(params, ("outbox: no SMTP connection", "mbsync:"))

    def test_clear_names_its_step(self):
        conn = FakeConn()
        db.clear_error(conn, db.TEST_MAIL)
        self.assertEqual(conn.sql, [(CLEAR, ("deliver_test:",))])


if __name__ == "__main__":
    unittest.main()

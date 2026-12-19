package apps

import "strconv"

func init() {
	appHooks["postgres"] = hooks{
		env: func(r runCtx) map[string]string {
			return map[string]string{
				"POSTGRES_USER": "kingo", "POSTGRES_PASSWORD": r.sec.Postgres.Kingo, "POSTGRES_DB": "postgres",
				// initdb trusts 127.0.0.1 without a password, unless told (CI run
				// 46554529623: a wrong password let agent in)
				"POSTGRES_INITDB_ARGS": "--auth-host=scram-sha-256",
			}
		},
		// psql finds PostgreSQL by these (kingo 1.4); the agent knows only
		// its own role's password: agent's, or with the student's rights
		// agent_yours's, which has student's rights and agent's (initSQL)
		agent: func(c Course, a App, sec Secrets, yours bool) map[string]string {
			user, pass := "agent", sec.Postgres.Agent
			if yours {
				user, pass = AgentYoursRole, sec.Postgres.AgentYours
			}
			if pass == "" {
				return nil
			}
			return map[string]string{"PGHOST": "127.0.0.1", "PGPORT": strconv.Itoa(c.HostPort(a)), "PGUSER": user,
				"PGDATABASE": "classroom", "PGPASSWORD": pass}
		},
		yours: func(sec Secrets) string { return sec.Postgres.AgentYours },
	}
}

package apps

import "fmt"

// Rights are what the agents of a project may do in its course's apps
// (Frank, 19 Dec 2026: "kp projects agent-rights-in-apps limited|yours",
// for every app the agents reach).
type Rights string

const (
	// Limited: the agents' own roles and keys, as before there was a
	// choice: PostgreSQL's role agent, n8n's key that deletes nothing,
	// Metabase's connection as the role agent.
	Limited Rights = "limited"
	// Yours: what the student may do there. Logins of their own, which
	// kingo-pod takes back once no project of the course has Yours:
	// PostgreSQL's role agent_yours, with the rights of student and agent;
	// n8n's key with every scope; Metabase's key in the group
	// Administrators.
	Yours Rights = "yours"
)

// ParseRights is the rights named s: "limited" or "yours".
func ParseRights(s string) (Rights, error) {
	switch r := Rights(s); r {
	case Limited, Yours:
		return r, nil
	}
	return "", fmt.Errorf("the agents' rights in the apps are limited or yours, not %q", s)
}

// AgentYoursRole is PostgreSQL's login for the agents with the student's
// rights: it has the rights of the roles student and agent (initSQL).
const AgentYoursRole = "agent_yours"

// yoursSecrets makes or drops the passwords and keys for Rights Yours in
// sec, as c.YoursLogins wants them; it reports whether it changed sec. The
// keys in n8n and Metabase are made and taken back by their setUp, by
// their labels: here only PostgreSQL's password, which initSQL sets.
func yoursSecrets(c Course, sec *Secrets) bool {
	switch {
	case c.YoursLogins && sec.Postgres.AgentYours == "":
		sec.Postgres.AgentYours = password()
	case !c.YoursLogins && sec.Postgres.AgentYours != "":
		sec.Postgres.AgentYours = ""
	default:
		return false
	}
	return true
}

package apps

import "fmt"

// Rights are what the agents of a project may do in its course's apps
// (Frank, 19 Dec 2026: "kp projects agent-permissions-in-apps limited|full",
// for every app the agents reach; first called agent-rights-in-apps
// limited|yours, in rc.32).
type Rights string

const (
	// Limited: the agents' own roles and keys, as before there was a
	// choice: PostgreSQL's role agent, n8n's key that deletes nothing,
	// Metabase's connection as the role agent.
	Limited Rights = "limited"
	// Full: what the student may do there. Logins of their own, which
	// kingo-pod takes back once no project of the course has Full:
	// PostgreSQL's role agent_yours, with the rights of student and agent;
	// n8n's key with every scope; Metabase's key in the group
	// Administrators.
	Full Rights = "full"
)

// ParseRights is the rights named s: "limited" or "full".
func ParseRights(s string) (Rights, error) {
	switch r := Rights(s); r {
	case Limited, Full:
		return r, nil
	}
	return "", fmt.Errorf("the agents' permissions in the apps are limited or full, not %q", s)
}

// FromRC32 is the agents' permissions in the apps, now as kingo-pod
// writes them (permissions-in-apps), else old as rc.32 wrote them
// (rights-in-apps, in projects.toml and in a course's [agents]), where
// "yours" is "full". Anything else stays as it is, for ParseRights to judge.
func FromRC32(now, old string) string {
	switch {
	case now != "":
		return now
	case old == "yours":
		return string(Full)
	}
	return old
}

// AgentYoursRole is PostgreSQL's login for the agents with the student's
// rights: it has the rights of the roles student and agent (initSQL).
const AgentYoursRole = "agent_yours"

// yoursSecrets makes or drops the passwords and keys for Rights Full in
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

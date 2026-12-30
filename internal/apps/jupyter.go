package apps

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ProjectPackages is the variant of Jupyter whose notebooks have the
// packages of the project: those of its pyproject.toml and uv.lock, the
// list that the agent's uv keeps too (plan of 30 Dec 2026; Frank: "ja, es
// geht ja gerade darum dass mit kp und claude zu verbinden"). It sees the
// whole project, read-only, because uv needs the list as it is now, and so
// that a path such as ../course-material/sales.csv is the same for the
// agent and in a notebook.
const ProjectPackages = "project-packages"

// Jupyter, for the course's optimization (plan of step 6, part 6f):
// notebooks in Python and Julia, in the project's notebooks/, with a token
// of its own. jupyter-mcp runs inside it
// (images/jupyter-python-julia-jump-ipopt): the agent works in the same
// notebooks at /mcp, with the same token. Jupyter gets the role
// agent of PostgreSQL, not student: through jupyter-mcp the agent runs code
// there, outside its sandbox, and so its rights stay its own (read
// classroom, build only in the schema project). No key for models.
//
// n8n gets the way in too (part 6o; Frank, 5 Dec: "Über jupyter-mcp"): the
// credential Jupyter (run code), for the MCP Client node and the MCP Client Tool of an
// AI Agent, so that a workflow runs code in Jupyter's kernel. It gives n8n
// no more of PostgreSQL than its own role student has, which reads and
// writes public and project; agent reads public and builds in project.
func init() {
	appHooks["jupyter"] = hooks{
		env: func(r runCtx) map[string]string {
			env := classroomEnv("agent", r.sec.Postgres.Agent)
			// Jupyter Server takes its token from JUPYTER_TOKEN
			env["JUPYTER_TOKEN"] = r.sec.Get("jupyter", "token")
			return env
		},
		agent: func(c Course, a App, sec Secrets, _ bool) map[string]string {
			token := sec.Get("jupyter", "token")
			if token == "" {
				return nil
			}
			env := map[string]string{"JUPYTER_URL": c.LocalURL(a), "JUPYTER_TOKEN": token}
			// the address a workflow the agent builds gives the MCP Client
			// node: n8n's, in the course's network, not this laptop's
			if c.Runs("n8n") {
				env["N8N_JUPYTER_MCP_URL"] = NetworkURL(a) + appHooks["jupyter"].mcp.path
			}
			return env
		},
		// jupyter-mcp-server's extension: "Jupyter's identity provider still
		// authenticates the incoming MCP request" (its docs)
		mcp: struct{ path, tokenVar string }{"/mcp", "JUPYTER_TOKEN"},
		ready: func(ctx context.Context, m *Manager, c Course, started time.Time) error {
			return m.projectPackages(ctx, c, started)
		},
		// n8n's MCP Client nodes send the token as "Authorization: Bearer"
		// (credential httpBearerAuth, n8n 2.47.7,
		// nodes-langchain/nodes/mcp/shared), which Jupyter's identity
		// provider takes as it takes "token". Only for Jupyter's own name
		// in the course's network: n8n refuses the credential for any other
		// address ("Allowed Domains", the MCP nodes check it as the HTTP
		// Request node does).
		credentials: func(c Course, sec Secrets) []n8nCredential {
			return []n8nCredential{{Name: CredJupyter, Type: "httpBearerAuth", Data: map[string]any{
				"token":                     sec.Get("jupyter", "token"),
				"allowedHttpRequestDomains": "domains", "allowedDomains": strings.Join(c.networkNames("jupyter"), ","),
			}}}
		},
		login: func(sec Secrets) [][2]string {
			if token := sec.Get("jupyter", "token"); token != "" {
				return [][2]string{{"Token", token}}
			}
			return nil
		},
		// logged in already (Jupyter's ?token=)
		open: func(sec Secrets) string { return "/lab?token=" + sec.Get("jupyter", "token") },
	}
}

// projectPackages gets the packages of the project into Jupyter (its
// variant ProjectPackages) while the student waits for the apps anyway,
// not in front of their first notebook. Each kernel does the same before it
// starts (images/jupyter-uv-project-packages/packages), so a failure here,
// as without the internet, is only said: that notebook's first cell says
// why. Not for a Jupyter that ran on (started zero): a notebook may be at
// work there, and new packages would mix with those it has in memory (code
// review of J2). Nothing to do takes about a second. With PackagesLater
// they come in the background, and a notebook opened meanwhile waits.
func (m *Manager) projectPackages(ctx context.Context, c Course, started time.Time) error {
	if started.IsZero() || c.Variants["jupyter"] != ProjectPackages {
		return nil
	}
	run := []string{c.Container("jupyter"), "/opt/kingo/packages"}
	if m.PackagesLater {
		output(ctx, m.Podman, nil, append([]string{"exec", "-d"}, run...)...)
		return ctx.Err()
	}
	what := "Python"
	if _, err := os.Stat(filepath.Join(c.Dir, "pyproject.toml")); err == nil {
		what = "the packages of pyproject.toml"
	}
	slow := time.AfterFunc(3*time.Second, func() { m.say("kingo-pod is getting %s for Jupyter …", what) })
	_, err := output(ctx, m.Podman, nil, append([]string{"exec"}, run...)...)
	slow.Stop()
	if err != nil && ctx.Err() == nil {
		m.say("! Jupyter did not get %s. A notebook starts all the same, and its first cell says why.", what)
	}
	return ctx.Err()
}

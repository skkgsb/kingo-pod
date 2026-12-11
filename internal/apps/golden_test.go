package apps

import (
	"slices"
	"testing"
)

// TestConfigSumsStay: a container whose sum changes is made anew on every
// laptop at the next start. The sums of a course on set 2.0.0 stay as they
// are, unless a part means to change them (plan of step 6, part 6-0): such
// a part changes them here, and names it in its commit and in the upgrade
// test.
func TestConfigSumsStay(t *testing.T) {
	c := Course{Name: "ai-mba-2027", Offset: 2028, On: []string{"n8n", "langflow"}, From: "2.0.0", Dir: "/home/student/ai-mba-2027"}
	m := &Manager{TZ: "Asia/Seoul"}
	var sec Secrets
	sec.Postgres.Kingo, sec.Postgres.N8n, sec.Postgres.Langflow = "kingopw", "n8npw", "langflowpw"
	want := map[bool]map[string]string{
		true:  {"postgres": "1b70b8f930b42565", "n8n": "f3ff42e30ce02b81", "langflow": "46ea0ec853a8d56a", "n8n-runners": "409adac6caa3cdf6"},
		false: {"postgres": "1b70b8f930b42565", "n8n": "c011bd25607a3f79", "langflow": "47819d6afe1d7c45", "n8n-runners": "409adac6caa3cdf6"},
	}
	for _, keepID := range []bool{true, false} {
		for _, a := range c.Apps() {
			img, err := c.Image(a.Name)
			if err != nil {
				t.Fatal(err)
			}
			args, env := m.runArgs(c, a, sec, keepID, testIPs)
			if got := configSum(slices.Concat(args, []string{img.Ref()}, env)); got != want[keepID][a.Name] {
				t.Errorf("%s (keep-id %v): sum %s, want %s", a.Name, keepID, got, want[keepID][a.Name])
			}
		}
	}
}

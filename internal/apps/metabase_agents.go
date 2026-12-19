package apps

import (
	"context"
	"fmt"
	"strconv"
)

// The agents' way into Metabase (Frank, 19 Dec 2026): a key of their own.
// With limited rights it is in the group metabaseAgentsGroup, which may
// query only the connection MetabaseAgentsDB, as the role agent, and keep
// questions and dashboards only in the collection MetabaseAgentsCollection.
// With the student's rights (Rights Yours) it is a key in the group
// Administrators, as the student's account is.
//
// Metabase 0.64 adds up the rights of a person's groups, and every key's
// person is in the group All Users too (api_keys/models/api_key.clj). So
// kingo-pod takes from All Users the connection classroom and every
// collection: Metabase's only person is the student, an administrator, who
// keeps them. Without Metabase's paid features a group cannot be barred
// from a connection: "no" questions of its own there, and no collection
// with questions on it, is what is left.
const (
	metabaseAgentsGroup = "agents (kingo-pod)"
	// MetabaseAgentsDB is the agents' connection with limited rights, as
	// the role agent.
	MetabaseAgentsDB = "classroom (agents)"
	// MetabaseAgentsCollection is where the agents with limited rights
	// keep their questions and dashboards.
	MetabaseAgentsCollection = "Made by the agents"
	metabaseAgentsKey        = "agents (kingo-pod)"
	metabaseYoursKey         = "agents with your rights (kingo-pod)"
)

// metabaseNoQueries and metabaseQueries are a group's rights on a
// connection in Metabase 0.64's graph (permissions_rest/schema.clj): no
// questions of its own; questions with SQL too, and their results.
var (
	metabaseNoQueries = map[string]any{"view-data": "unrestricted", "create-queries": "no",
		"download": map[string]any{"schemas": "none"}, "data-model": map[string]any{"schemas": "none"}, "details": "no"}
	metabaseQueries = map[string]any{"view-data": "unrestricted", "create-queries": "query-builder-and-native",
		"download": map[string]any{"schemas": "full"}, "data-model": map[string]any{"schemas": "none"}, "details": "no"}
)

// metabaseAgents gives the agents their way into Metabase, with kingo's
// key: the group, the connection, the collection and the rights once, the
// keys at each start while they work.
func (m *Manager) metabaseAgents(ctx context.Context, c Course, sec *Secrets, save func() error) error {
	key := m.metabaseAPI(c, *sec)
	var groups []struct {
		ID    int    `json:"id"`
		Name  string `json:"name"`
		Magic string `json:"magic_group_type"`
	}
	if err := key.do(ctx, "GET", "/api/permissions/group", nil, &groups); err != nil {
		return err
	}
	all, admin, agents := 0, 0, 0
	for _, g := range groups {
		switch {
		case g.Magic == "all-internal-users":
			all = g.ID
		case g.Magic == "admin":
			admin = g.ID
		case g.Name == metabaseAgentsGroup:
			agents = g.ID
		}
	}
	if all == 0 || admin == 0 {
		return fmt.Errorf("Metabase has no group All Users or Administrators")
	}
	if agents == 0 {
		var made struct {
			ID int `json:"id"`
		}
		if err := key.do(ctx, "POST", "/api/permissions/group", map[string]any{"name": metabaseAgentsGroup}, &made); err != nil {
			return fmt.Errorf("Metabase did not make the group for the agents: %w", err)
		}
		agents = made.ID
	}
	classroom, theirs, err := m.metabaseAgentsDatabase(ctx, key, sec, save)
	if err != nil {
		return err
	}
	if err := m.metabaseAgentsRights(ctx, key, all, agents, classroom, theirs, sec, save); err != nil {
		return err
	}
	if err := m.metabaseKey(ctx, c, key, metabaseAgentsKey, agents, &sec.Metabase.AgentKey, true, save); err != nil {
		return err
	}
	return m.metabaseKey(ctx, c, key, metabaseYoursKey, admin, &sec.Metabase.YoursKey, c.Rights == Yours, save)
}

// metabaseAgentsDatabase puts the connection classroom (agents) into Metabase,
// as the role agent, as metabaseClassroom puts classroom; it returns the
// IDs of both.
func (m *Manager) metabaseAgentsDatabase(ctx context.Context, key api, sec *Secrets, save func() error) (classroom, theirs int, err error) {
	find := func() error {
		var list struct {
			Data []struct {
				ID     int    `json:"id"`
				Name   string `json:"name"`
				Engine string `json:"engine"`
			} `json:"data"`
		}
		if err := key.do(ctx, "GET", "/api/database", nil, &list); err != nil {
			return err
		}
		for _, d := range list.Data {
			switch {
			case d.Engine != "postgres":
			case d.Name == "classroom":
				classroom = d.ID
			case d.Name == MetabaseAgentsDB:
				theirs = d.ID
			}
		}
		return nil
	}
	if err := find(); err != nil {
		return 0, 0, err
	}
	if classroom == 0 {
		return 0, 0, fmt.Errorf("Metabase has no database classroom")
	}
	details := map[string]any{"host": NetworkHost("postgres"), "port": 5432, "dbname": "classroom",
		"user": "agent", "password": sec.Postgres.Agent, "ssl": false}
	err = sec.put(slot("metabase", MetabaseAgentsDB), sumOf(details), theirs != 0,
		func() error {
			body := map[string]any{"name": MetabaseAgentsDB, "engine": "postgres", "details": details}
			if err := key.do(ctx, "POST", "/api/database", body, nil); err != nil {
				return fmt.Errorf("Metabase did not take the database %s: %w", MetabaseAgentsDB, err)
			}
			return find()
		},
		func() error {
			if err := key.do(ctx, "PUT", "/api/database/"+strconv.Itoa(theirs), map[string]any{"details": details}, nil); err != nil {
				return fmt.Errorf("Metabase did not take the new password of %s: %w", MetabaseAgentsDB, err)
			}
			return nil
		}, save)
	if err == nil && theirs == 0 {
		err = fmt.Errorf("Metabase did not keep the database %s", MetabaseAgentsDB)
	}
	return classroom, theirs, err
}

// metabaseAgentsRights makes the agents' collection and gives the rights:
// All Users nothing on classroom, on the agents' connection or in any
// collection; the agents' group questions only on their connection, and
// only in their collection. Once for these IDs: a student who gives more
// in Metabase's page keeps it.
func (m *Manager) metabaseAgentsRights(ctx context.Context, key api, all, agents, classroom, theirs int, sec *Secrets, save func() error) error {
	var colls []struct {
		ID       any    `json:"id"` // "root" too
		Name     string `json:"name"`
		Location string `json:"location"`
		Archived bool   `json:"archived"`
		Personal any    `json:"personal_owner_id"`
	}
	if err := key.do(ctx, "GET", "/api/collection", nil, &colls); err != nil {
		return err
	}
	collection := 0
	var others []int
	for _, cl := range colls {
		id, ok := cl.ID.(float64)
		switch {
		case !ok || cl.Personal != nil:
		case cl.Name == MetabaseAgentsCollection && cl.Location == "/" && !cl.Archived && collection == 0:
			collection = int(id)
		default:
			others = append(others, int(id))
		}
	}
	slotName := slot("metabase", "agents' rights")
	want := sumOf(all, agents, classroom, theirs, collection)
	if collection != 0 && sec.Sums[slotName] == want {
		return nil
	}
	// All Users first: a collection made at the root takes the root's rights
	graph := func(path string, groups map[string]any) error {
		var now struct {
			Revision int `json:"revision"`
		}
		if err := key.do(ctx, "GET", path, nil, &now); err != nil {
			return err
		}
		return key.do(ctx, "PUT", path, map[string]any{"revision": now.Revision, "groups": groups}, nil)
	}
	none := map[string]any{"root": "none"}
	for _, id := range others {
		none[strconv.Itoa(id)] = "none"
	}
	if err := graph("/api/collection/graph", map[string]any{strconv.Itoa(all): none}); err != nil {
		return fmt.Errorf("Metabase did not take the rights of All Users in the collections: %w", err)
	}
	if collection == 0 {
		var made struct {
			ID int `json:"id"`
		}
		body := map[string]any{"name": MetabaseAgentsCollection, "description": "Questions and dashboards of the coding agents, which kingo-pod started."}
		if err := key.do(ctx, "POST", "/api/collection", body, &made); err != nil {
			return fmt.Errorf("Metabase did not make the collection for the agents: %w", err)
		}
		collection = made.ID
	}
	coll := strconv.Itoa(collection)
	if err := graph("/api/collection/graph", map[string]any{
		strconv.Itoa(all):    map[string]any{coll: "none"},
		strconv.Itoa(agents): map[string]any{"root": "none", coll: "write"},
	}); err != nil {
		return fmt.Errorf("Metabase did not take the agents' rights in their collection: %w", err)
	}
	cr, th := strconv.Itoa(classroom), strconv.Itoa(theirs)
	if err := graph("/api/permissions/graph", map[string]any{
		strconv.Itoa(all):    map[string]any{cr: metabaseNoQueries, th: metabaseNoQueries},
		strconv.Itoa(agents): map[string]any{cr: metabaseNoQueries, th: metabaseQueries},
	}); err != nil {
		return fmt.Errorf("Metabase did not take the agents' rights on the databases: %w", err)
	}
	return sec.note(slotName, sumOf(all, agents, classroom, theirs, collection), save)
}

// metabaseKey makes Metabase's API key called name in the group group
// when want and kingo has none that works, and takes it back when not
// want: by its name, as Metabase keeps a name once.
func (m *Manager) metabaseKey(ctx context.Context, c Course, key api, name string, group int, into *string, want bool, save func() error) error {
	if want && *into != "" {
		err := m.appAPI(c, "metabase", header("X-API-Key", *into)).do(ctx, "GET", "/api/user/current", nil, nil)
		if !keyGone(err) {
			return err // it works, or Metabase did not answer: it stays
		}
	}
	if !want && *into == "" {
		return nil
	}
	var keys []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	if err := key.do(ctx, "GET", "/api/api-key", nil, &keys); err != nil {
		return err
	}
	for _, k := range keys {
		if k.Name == name {
			if err := key.do(ctx, "DELETE", "/api/api-key/"+strconv.Itoa(k.ID), nil, nil); err != nil {
				return fmt.Errorf("Metabase did not delete the API key %q: %w", name, err)
			}
		}
	}
	*into = ""
	if err := save(); err != nil {
		return err
	}
	if !want {
		return nil
	}
	var made struct {
		Key string `json:"unmasked_key"`
	}
	if err := key.do(ctx, "POST", "/api/api-key", map[string]any{"group_id": group, "name": name}, &made); err != nil {
		return fmt.Errorf("Metabase did not make the API key %q: %w", name, err)
	}
	if made.Key == "" {
		return fmt.Errorf("Metabase did not give the API key %q", name)
	}
	*into = made.Key
	return save()
}

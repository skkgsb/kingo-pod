package keys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// A provider that a course or a student names by its addresses (plan
// "Anbieter mit Adresse", part D): kp asks it for its list of models with
// the key, which costs no tokens, and reads whether it accepts the key
// (provider.ModelsCheck).

// ErrNoList means the provider answered, but with no list of models:
// kp cannot tell from it whether it accepts the key, and the agents start
// all the same.
var ErrNoList = errors.New("the provider answered with no list of models")

// CheckModels asks a provider that a course or a student names for its
// list of models at url (provider.Provider.ModelsURL), with the key in the
// Authorization header, as nono puts it into the agents' requests, and
// with Anthropic's version header, which Anthropic's API wants and others
// do not read; without a key (value ""), with no Authorization, as a
// model server on this laptop takes none. A list ({"data": [...]}, as
// OpenAI's and Anthropic's APIs give it) means it accepts the key; with list, CheckModels reads the IDs
// in it, else it reads no further than the list's start (an agent's start
// waits for it). 401 is ErrRejected. Any other answer is ErrNoList: a 403
// may come for a key that may use models but not list them (OpenAI's
// restricted keys), and a 200 that is no list from a web page at a wrong
// address.
func CheckModels(ctx context.Context, client *http.Client, url, value string, list bool) ([]string, error) {
	header := []string{"anthropic-version", anthropicVersion}
	if value != "" {
		header = append(header, "Authorization", "Bearer "+value)
	}
	resp, err := get(ctx, client, url, header...)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, ErrRejected
	default:
		return nil, fmt.Errorf("%w (the error %d)", ErrNoList, resp.StatusCode)
	}
	ids, err := readList(json.NewDecoder(io.LimitReader(resp.Body, 16<<20)), list)
	if err != nil {
		return nil, fmt.Errorf("%w (its answer is no list)", ErrNoList)
	}
	return ids, nil
}

// readList reads a list of models, {"data": [{"id": …}, …], …}, from dec:
// with list the IDs in it, else only up to the start of "data".
func readList(dec *json.Decoder, list bool) ([]string, error) {
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("no object")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if key != "data" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return nil, err
			}
			continue
		}
		if !list {
			t, err := dec.Token()
			if err != nil || t != json.Delim('[') {
				return nil, errors.New("no list")
			}
			return nil, nil
		}
		var models []struct {
			ID string `json:"id"`
		}
		if err := dec.Decode(&models); err != nil || models == nil {
			return nil, errors.New("no list")
		}
		ids := []string{}
		for _, m := range models {
			if m.ID != "" {
				ids = append(ids, m.ID)
			}
		}
		return ids, nil
	}
	return nil, errors.New("no data")
}

// Listed says whether the provider named lists the model id among ids,
// the models it answered (CheckModels), also behind a folder of its own
// (Gemini lists models/gemini-2.0-flash); a provider that listed none is
// taken at its word.
func Listed(id, named string, ids []string) error {
	if len(ids) == 0 || slices.ContainsFunc(ids, func(listed string) bool { return listed == id || strings.HasSuffix(listed, "/"+id) }) {
		return nil
	}
	if like := didYouMean(id, ids); like != "" {
		return fmt.Errorf("%s lists no model %s. %s", named, id, like)
	}
	return fmt.Errorf("%s lists no model %s. Copy its ID from %s's list of models", named, id, named)
}

// OwnProvider is a provider that a student names for a key of their own
// by the address of each API it offers (kp keys add --address): the model
// the agents take there, with its context, which kp cannot look up there,
// and the addresses, by the API's name, as the provider's docs give them
// (provider.Named takes off what an agent adds itself). kp names it by
// the kind of the key. With every address on this laptop, it is a model
// server there (Local; part L1).
type OwnProvider struct {
	Model   string            `toml:"model"`
	Context int               `toml:"context"`
	Address map[string]string `toml:"address"`
}

// Provider is o as the provider of keys of the kind.
func (o OwnProvider) Provider(kind string) (provider.Provider, error) {
	if o.Local() {
		return provider.Local(kind, kind, o.Address)
	}
	return provider.Named(kind, kind, o.Address)
}

// Local reports whether o is a model server on this laptop: it names
// addresses, each one there (provider.CheckLocalBase).
func (o OwnProvider) Local() bool {
	for _, address := range o.Address {
		if provider.CheckLocalBase(address) != nil {
			return false
		}
	}
	return len(o.Address) > 0
}

// ModelOf is the model o names, with its context.
func (o OwnProvider) ModelOf() Model { return Model{ID: o.Model, Context: o.Context} }

// Check says whether o can be the provider of the agents for a key of the
// kind: an address kp takes for each API it names, and a model with its
// context that the provider takes (Model.CheckFor).
func (o OwnProvider) Check(kind string) error {
	if len(o.Address) == 0 {
		return errors.New("it names no address")
	}
	p, err := o.Provider(kind)
	if err != nil {
		return err
	}
	return o.ModelOf().CheckFor(p)
}

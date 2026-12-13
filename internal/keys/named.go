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
// do not read. 200 means it accepts the key, and CheckModels returns the
// IDs it lists (nil for none it can read); 401 and 403 are ErrRejected;
// any other answer is ErrNoList.
func CheckModels(ctx context.Context, client *http.Client, url, value string) ([]string, error) {
	resp, err := get(ctx, client, url, "Authorization", "Bearer "+value, "anthropic-version", "2023-06-01")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, ErrRejected
	default:
		return nil, fmt.Errorf("%w (the error %d)", ErrNoList, resp.StatusCode)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&list) != nil {
		return nil, nil
	}
	var ids []string
	for _, m := range list.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

// Listed says whether the provider named lists the model id among ids,
// the models it answered (CheckModels); a provider that listed none is
// taken at its word.
func Listed(id, named string, ids []string) error {
	if len(ids) == 0 || slices.Contains(ids, id) {
		return nil
	}
	if like := closest(id, ids, 3); len(like) > 0 {
		return fmt.Errorf("%s lists no model %s. Did you mean %s?", named, id, strings.Join(like, ", "))
	}
	return fmt.Errorf("%s lists no model %s. Copy its ID from %s's list of models", named, id, named)
}

// OwnProvider is a provider that a student names for a key of their own
// by the address of each API it offers (kp keys add --address): the model
// the agents take there, with its context, which kp cannot look up there,
// and the addresses, by the API's name, as the provider's docs give them
// (provider.Named takes off what an agent adds itself). kp names it by
// the kind of the key.
type OwnProvider struct {
	Model   string            `toml:"model"`
	Context int               `toml:"context"`
	Address map[string]string `toml:"address"`
}

// Provider is o as the provider of keys of the kind.
func (o OwnProvider) Provider(kind string) (provider.Provider, error) {
	return provider.Named(kind, kind, o.Address)
}

// ModelOf is the model o names, with its context.
func (o OwnProvider) ModelOf() Model { return Model{ID: o.Model, Context: o.Context} }

// Check says whether o can be the provider of the agents for a key of the
// kind: an address kp takes for each API it names, and a model with its
// context (Model.CheckAt).
func (o OwnProvider) Check(kind string) error {
	if len(o.Address) == 0 {
		return errors.New("it names no address")
	}
	if _, err := o.Provider(kind); err != nil {
		return err
	}
	return o.ModelOf().CheckAt(kind)
}

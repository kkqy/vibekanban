package service

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/modhost"
)

type KeyStatus struct {
	Name        string `json:"name"`
	Saved       bool   `json:"saved"`
	Environment bool   `json:"environment"`
}

func (b *Agents) Keys() ([]KeyStatus, error) {
	names, err := modhost.Collect(b.DB, `SELECT json_extract(body,'$.keyEnv') FROM suppliers
		WHERE json_extract(body,'$.keyEnv') != ''`, modhost.ScanString)
	if err != nil {
		return nil, err
	}
	keys := *b.Credentials.Load()
	for _, a := range b.Runner.Agents() {
		if name := agent.ClientKey(a.ID); name != "" {
			names = append(names, name)
		}
	}
	names = slices.AppendSeq(names, maps.Keys(keys))
	slices.Sort(names)
	var result []KeyStatus
	for _, name := range slices.Compact(names) {
		result = append(result, KeyStatus{name, keys[name] != "", os.Getenv(name) != ""})
	}
	return result, nil
}

func (b *Agents) SetKey(name, value string, remove bool) (KeyStatus, error) {
	if !agent.ValidKeyName(name) {
		return KeyStatus{}, errors.New("请填写有效的密钥名称，例如 TEAM_API_KEY")
	}
	value = strings.TrimSpace(value)
	if !remove && value == "" {
		return KeyStatus{}, errors.New("请填写密钥")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	keys := maps.Clone(*b.Credentials.Load())
	if remove {
		delete(keys, name)
	} else {
		keys[name] = value
	}
	if err := b.SaveJSON("credentials.json", keys); err != nil {
		return KeyStatus{}, err
	}
	b.Credentials.Store(&keys)
	b.Notify(false)
	return KeyStatus{name, !remove, os.Getenv(name) != ""}, nil
}

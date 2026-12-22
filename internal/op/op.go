// Package op wraps the 1Password CLI. Every call goes through execx with an argument list,
// and the token travels only in the child's environment.
package op

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/execx"
)

// Vault is a vault as listed by `op vault list`.
type Vault struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// VaultNames returns the vaults' names in order. It is never nil, so an empty
// list encodes as [] in JSON.
func VaultNames(vaults []Vault) []string {
	names := make([]string, len(vaults))
	for i, vault := range vaults {
		names[i] = vault.Name
	}

	return names
}

// ItemSummary is an item as listed by `op item list`.
type ItemSummary struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Client runs `op`. Token, when set, overrides the environment's token; the
// setup flow uses it to verify a token before saving it.
type Client struct {
	Runner execx.Runner
	Token  string
}

// errNotInstalled carries the install hint shown when `op` is missing.
var errNotInstalled = errors.New("1Password CLI (op) not found. Install it with: brew install 1password-cli")

func friendly(err error) error {
	if errors.Is(err, execx.ErrNotFound) {
		return apperr.Wrap(apperr.OpMissing, fmt.Errorf("%w (%w)", errNotInstalled, err))
	}

	return apperr.Wrap(apperr.OpFailed, err)
}

// exec runs an `op` subcommand with `--cache` appended and returns its stdout.
func (c Client) exec(ctx context.Context, args ...string) ([]byte, error) {
	cmd := execx.Cmd{Name: "op", Args: slices.Concat(args, []string{"--cache"})}
	if c.Token != "" {
		cmd.Env = []string{config.EnvToken + "=" + c.Token}
	}

	out, err := c.Runner.Run(ctx, cmd)
	if err != nil {
		return nil, friendly(err)
	}

	return out, nil
}

// Version checks that `op` is installed and returns its version.
func (c Client) Version(ctx context.Context) (string, error) {
	out, err := c.Runner.Run(ctx, execx.Cmd{Name: "op", Args: []string{"--version"}})
	if err != nil {
		return "", friendly(err)
	}

	return strings.TrimSpace(string(out)), nil
}

// ListVaults lists the vaults the token can read.
func (c Client) ListVaults(ctx context.Context) ([]Vault, error) {
	var vaults []Vault
	if err := c.execJSON(ctx, &vaults, "vault", "list", "--format", "json"); err != nil {
		return nil, err
	}

	return vaults, nil
}

// ListItems lists a vault's items.
func (c Client) ListItems(ctx context.Context, vaultID string) ([]ItemSummary, error) {
	var items []ItemSummary
	if err := c.execJSON(ctx, &items, "item", "list", "--vault", vaultID, "--format", "json"); err != nil {
		return nil, err
	}

	return items, nil
}

// GetItem returns one item's full JSON exactly as op printed it.
func (c Client) GetItem(ctx context.Context, itemID, vaultID string) (json.RawMessage, error) {
	out, err := c.exec(ctx, "item", "get", itemID, "--vault", vaultID, "--format", "json")
	if err != nil {
		return nil, err
	}

	if !json.Valid(out) {
		return nil, apperr.New(apperr.OpFailed, "op item get returned invalid JSON for item "+itemID)
	}

	return json.RawMessage(out), nil
}

func (c Client) execJSON(ctx context.Context, dst any, args ...string) error {
	out, err := c.exec(ctx, args...)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(out, dst); err != nil {
		return apperr.Wrap(apperr.OpFailed, fmt.Errorf("parse op %s output: %w", strings.Join(args[:2], " "), err))
	}

	return nil
}

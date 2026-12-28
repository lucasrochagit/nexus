package nexus

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

var (
	testNamespace = Group{Kind: GroupNamespace, Name: "checkout-api"}
	testGlobal    = Group{Kind: GroupScope, Name: "global"}
	testPayments  = Group{Kind: GroupScope, Name: "payments"}
	testOrders    = Group{Kind: GroupScope, Name: "orders"}
)

// stubProvider returns fixed data, or an error, for any group.
type stubProvider struct {
	configs map[string][]byte
	err     error
}

func (p *stubProvider) Get(_ context.Context, _ Group, key string) ([]byte, bool, error) {
	data, found := p.configs[key]
	return data, found, p.err
}

func (p *stubProvider) GetAll(context.Context, Group) (map[string][]byte, error) {
	return p.configs, p.err
}

// blockedProvider only returns when the context is done.
type blockedProvider struct{ stubProvider }

func (p *blockedProvider) Get(ctx context.Context, _ Group, _ string) ([]byte, bool, error) {
	<-ctx.Done()
	return nil, false, ctx.Err()
}

// newTestClient returns a client of the checkout-api namespace with the payments
// scope, and the buffer that receives its logs.
func newTestClient(t *testing.T, provider Provider, mode Mode) (*Client, *bytes.Buffer) {
	logs := &bytes.Buffer{}
	client, err := New(Options{
		Namespace: "checkout-api",
		Scopes:    []string{"payments"},
		Provider:  provider,
		Mode:      mode,
		Logger:    slog.New(slog.NewTextHandler(logs, nil)),
	})
	assert.NoError(t, err)
	return client, logs
}

func loadAll(t *testing.T, client *Client) {
	assert.NoError(t, client.update(context.Background()))
}

func TestOptionsSetDefaults(t *testing.T) {
	t.Run("Should fill only the options that are not set", func(t *testing.T) {
		opts := Options{ReadTimeout: time.Second}
		opts.setDefaults()
		assert.Equal(t, ModeMemory, opts.Mode)
		assert.Equal(t, time.Second, opts.ReadTimeout)
		assert.Equal(t, defaultFallbackLogInterval, opts.FallbackLogInterval)
		assert.Equal(t, slog.Default(), opts.Logger)
	})
	t.Run("Should ignore the log interval if all fallbacks must be logged", func(t *testing.T) {
		opts := Options{FallbackLogInterval: time.Hour, LogAllFallbacks: true}
		opts.setDefaults()
		assert.Zero(t, opts.FallbackLogInterval)
	})
}

func TestNew(t *testing.T) {
	t.Run("Should return an error if an option is invalid", func(t *testing.T) {
		tests := []struct {
			opts Options
			want string
		}{
			{Options{Provider: &stubProvider{}}, "namespace"},
			{Options{Namespace: "a:b", Provider: &stubProvider{}}, "namespace"},
			{Options{Namespace: "checkout-api"}, "provider"},
			{Options{Namespace: "checkout-api", Provider: &stubProvider{}, Scopes: []string{"a b"}}, "scope"},
			{Options{Namespace: "checkout-api", Provider: &stubProvider{}, Mode: 9}, "mode"},
			{Options{Namespace: "checkout-api", Provider: &stubProvider{}, ReadTimeout: -1}, "timeout"},
			{Options{Namespace: "checkout-api", Provider: &stubProvider{}, FallbackLogInterval: -1}, "log interval"},
			{Options{Namespace: "checkout-api", Provider: &stubProvider{}, RefreshInterval: -1}, "refresh interval"},
		}
		for _, test := range tests {
			_, err := New(test.opts)
			assert.ErrorContains(t, err, test.want)
		}
	})
}

func TestClientLoad(t *testing.T) {
	t.Run("Should leave out invalid configs and log them", func(t *testing.T) {
		client, logs := newTestClient(t, &stubProvider{configs: map[string][]byte{
			"valid":   []byte(`{"type":"integer","value":1}`),
			"invalid": []byte(`{"type":"integer","value":"1"}`),
		}}, ModeMemory)
		loadAll(t, client)

		assert.Equal(t, 1, client.GetInt(context.Background(), "valid", 0))
		assert.Contains(t, logs.String(), "invalid config ignored")
		assert.Contains(t, logs.String(), "key=invalid")
		assert.NotContains(t, logs.String(), "key=valid")
	})
	t.Run("Should keep the loaded configs if the provider fails", func(t *testing.T) {
		provider := &stubProvider{configs: map[string][]byte{"key": []byte(`{"type":"integer","value":1}`)}}
		client, _ := newTestClient(t, provider, ModeMemory)
		loadAll(t, client)

		provider.err = errors.New("connection refused")
		err := client.load(context.Background(), testNamespace)
		assert.ErrorIs(t, err, provider.err)
		assert.Equal(t, 1, client.GetInt(context.Background(), "key", 0))
	})
	t.Run("Should remove configs that no longer exist", func(t *testing.T) {
		provider := &stubProvider{configs: map[string][]byte{"key": []byte(`{"type":"integer","value":1}`)}}
		client, _ := newTestClient(t, provider, ModeMemory)
		loadAll(t, client)

		provider.configs = nil
		loadAll(t, client)
		assert.Equal(t, 0, client.GetInt(context.Background(), "key", 0))
	})
}

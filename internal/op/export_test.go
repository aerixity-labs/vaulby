package op

import "context"

// Exec exposes exec to the tests.
func (c Client) Exec(ctx context.Context, args ...string) ([]byte, error) {
	return c.exec(ctx, args...)
}

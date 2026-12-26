// Package pin tells the version commands to act on one pin, not on the default.
package pin

import "context"

type key struct{}

// With makes update and use change the pin of name.
func With(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, key{}, name)
}

// From is the name given to With, or empty.
func From(ctx context.Context) string {
	name, _ := ctx.Value(key{}).(string)
	return name
}

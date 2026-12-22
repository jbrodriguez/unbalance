package domain

import "github.com/cskr/pubsub"

type Context struct {
	Config

	Port string
	// SetupCodeFile is where the daemon writes the one-time code that
	// authorizes setting the first password.
	SetupCodeFile string
	Hub           *pubsub.PubSub
}

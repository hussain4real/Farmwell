package commands

import (
	"context"

	"go.laravel.com/console"
)

// Inspire displays an inspiring quote mirroring routes/console.php.
type Inspire struct{}

func (*Inspire) Name() string        { return "inspire" }
func (*Inspire) Description() string { return "Display an inspiring quote" }

var inspiringQuotes = []string{
	"Simplicity is the ultimate sophistication. — Leonardo da Vinci",
	"He who is not courageous enough to take risks will accomplish nothing in life. — Muhammad Ali",
	"Quality is not an act, it is a habit. — Aristotle",
	"Well begun is half done. — Aristotle",
	"The best time to plant a tree was 20 years ago. The second best time is now.",
}

func (*Inspire) Run(ctx context.Context, c *console.Console) error {
	c.Info(inspiringQuotes[0])
	return nil
}

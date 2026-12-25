package assistant

import "testing"

func TestWsExtractExplicitRef(t *testing.T) {
	tests := []struct {
		name    string
		message string
		want    string
	}{
		// False positives that must return "".
		{
			name:    "parenthetical modify any farm",
			message: "For a UI display check only (do not record or modify any farm data), please reply with a table",
			want:    "",
		},
		{
			name:    "do not change any farm settings",
			message: "Do not change any farm settings",
			want:    "",
		},
		{
			name:    "explain farm data",
			message: "Can you explain farm data and crop rotation?",
			want:    "",
		},
		{
			name:    "improve my farm yield",
			message: "How do I improve my farm yield?",
			want:    "",
		},
		{
			name:    "who owns this farm",
			message: "Who owns this farm?",
			want:    "",
		},
		{
			name:    "list upcoming farm tasks",
			message: "List our upcoming farm tasks",
			want:    "",
		},
		{
			name:    "organic farm practices",
			message: "What are good organic farm practices for broilers?",
			want:    "",
		},
		{
			name:    "compare poultry and fish farm costs",
			message: "Help me compare poultry and fish farm costs",
			want:    "",
		},
		{
			name:    "contraction dont touch any farm records",
			message: "Don't touch any farm records",
			want:    "",
		},
		{
			name:    "contraction dont touch farm records",
			message: "Don't touch farm records",
			want:    "",
		},
		{
			name:    "todays farm summary",
			message: "What's today's farm summary?",
			want:    "",
		},
		{
			name:    "yesterdays farm expenses",
			message: "Let's check yesterday's farm expenses",
			want:    "",
		},

		// True positives that must still extract accurately.
		{
			name:    "alpha farm question",
			message: "How is Alpha Farm doing?",
			want:    "Alpha Farm",
		},
		{
			name:    "check greenfield farm",
			message: "Check Greenfield Farm",
			want:    "Greenfield Farm",
		},
		{
			name:    "switch to named plural farms",
			message: "Switch to MDSXclusive Farms",
			want:    "MDSXclusive Farms",
		},
		{
			name:    "possessive named fish farm",
			message: "Check Muhammed Sanni's Fish Farm",
			want:    "Muhammed Sanni's Fish Farm",
		},
		{
			name:    "ampersand farm name preserved",
			message: "Check Smith & Sons Farm",
			want:    "Smith & Sons Farm",
		},
		{
			name:    "sunrise farm expenses",
			message: "Check Sunrise Farm expenses",
			want:    "Sunrise Farm",
		},
		{
			name:    "named orchard",
			message: "Can you check Zaria Orchard?",
			want:    "Zaria Orchard",
		},
		{
			name:    "unknown workspace",
			message: "What is the status of Unknown Workspace?",
			want:    "Unknown Workspace",
		},
		{
			name:    "dont check named farm",
			message: "Don't check Greenfield Farm",
			want:    "Greenfield Farm",
		},
		{
			name:    "later real reference not shadowed by earlier generic phrase",
			message: "Do not modify my farm data, just check Nonexistent Farm",
			want:    "Nonexistent Farm",
		},
		{
			name:    "open multi-word workspace",
			message: "Open Farmwell Role Testing workspace",
			want:    "Farmwell Role Testing workspace",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := wsExtractExplicitRef(tc.message)
			if got != tc.want {
				t.Fatalf("wsExtractExplicitRef(%q) = %q, want %q", tc.message, got, tc.want)
			}
		})
	}
}

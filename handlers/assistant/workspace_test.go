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
		{
			name:    "modal will farm prices",
			message: "Will farm prices drop next month?",
			want:    "",
		},
		{
			name:    "modal may farm workers",
			message: "May farm workers edit expenses?",
			want:    "",
		},
		{
			name:    "modal can farm staff",
			message: "Can farm staff see finance?",
			want:    "",
		},
		{
			name:    "how will farm expenses change",
			message: "How will farm expenses change?",
			want:    "",
		},
		{
			name:    "we may farm catfish",
			message: "We may farm catfish next season",
			want:    "",
		},
		{
			name:    "contraction thats farm data",
			message: "That's farm data",
			want:    "",
		},
		{
			name:    "contraction lets farm tilapia",
			message: "Let's farm tilapia next season",
			want:    "",
		},
		{
			name:    "all caps do not modify any farm data",
			message: "DO NOT MODIFY ANY FARM DATA",
			want:    "",
		},
		{
			name:    "clause-start verb clear farm cache",
			message: "Clear Farm cache",
			want:    "",
		},
		{
			name:    "clause-start verb open farm settings",
			message: "Open Farm settings",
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
		{
			name:    "possessive proper name will",
			message: "Check Will's Farm",
			want:    "Will's Farm",
		},
		{
			name:    "lowercase possessive proper name will",
			message: "check will's farm",
			want:    "will's farm",
		},
		{
			name:    "clause-start possessive will",
			message: "Will's Farm expenses",
			want:    "Will's Farm",
		},
		{
			name:    "check full possessive name will smith",
			message: "Check Will Smith's Farm",
			want:    "Will Smith's Farm",
		},
		{
			name:    "clause-start full possessive name will smith",
			message: "Will Smith's Farm is over budget",
			want:    "Will Smith's Farm",
		},
		{
			name:    "show expenses on may farm",
			message: "Show expenses on May Farm",
			want:    "May Farm",
		},
		{
			name:    "check may farm",
			message: "Check May Farm",
			want:    "May Farm",
		},
		{
			name:    "clause-start may farm expenses",
			message: "May Farm expenses",
			want:    "May Farm",
		},
		{
			name:    "check possessive may fish farm",
			message: "Check May's Fish Farm",
			want:    "May's Fish Farm",
		},
		{
			name:    "clause-start may and sons farm",
			message: "May & Sons Farm status",
			want:    "May & Sons Farm",
		},
		{
			name:    "possessive proper name can",
			message: "Check Can's Farm",
			want:    "Can's Farm",
		},
		{
			name:    "still creek farm",
			message: "Switch to Still Creek Farm",
			want:    "Still Creek Farm",
		},
		{
			name:    "clear water farm",
			message: "How is Clear Water Farm?",
			want:    "Clear Water Farm",
		},
		{
			name:    "open meadow farm",
			message: "Show Open Meadow Farm",
			want:    "Open Meadow Farm",
		},
		{
			name:    "post oak farm",
			message: "Show expenses on Post Oak Farm",
			want:    "Post Oak Farm",
		},
		{
			name:    "link farm",
			message: "Check Link Farm",
			want:    "Link Farm",
		},
		{
			name:    "whats wills farm status",
			message: "What's Will's Farm status?",
			want:    "Will's Farm",
		},
		{
			name:    "how do i improve my organic farm practices",
			message: "How do I improve my organic farm practices?",
			want:    "",
		},
		{
			name:    "acme organic farm",
			message: "Show expenses on Acme Organic Farm",
			want:    "Acme Organic Farm",
		},
		{
			name:    "small organic farm",
			message: "Show expenses on Small Organic Farm",
			want:    "Small Organic Farm",
		},
		{
			name:    "check no farm",
			message: "Check No Farm",
			want:    "",
		},
		{
			name:    "check my farm",
			message: "Check My Farm",
			want:    "",
		},
		{
			name:    "title-cased do not modify any farm data",
			message: "Do Not Modify Any Farm Data",
			want:    "",
		},
		{
			name:    "check no limits farm",
			message: "Check No Limits Farm",
			want:    "No Limits Farm",
		},
		{
			name:    "no limits farm expenses",
			message: "No Limits Farm expenses",
			want:    "No Limits Farm",
		},
		{
			name:    "check all seasons farm",
			message: "Check All Seasons Farm",
			want:    "All Seasons Farm",
		},
		{
			name:    "check over the hill farm",
			message: "Check Over The Hill Farm",
			want:    "Over The Hill Farm",
		},
		{
			name:    "over the hill farm is open",
			message: "Over The Hill Farm is open",
			want:    "Over The Hill Farm",
		},
		{
			name:    "check just right farm",
			message: "Check Just Right Farm",
			want:    "Just Right Farm",
		},
		{
			name:    "check no limits possessive farm",
			message: "Check No Limit's farm",
			want:    "No Limit's farm",
		},
		{
			name:    "show expenses on greenfield farm title-cased",
			message: "Show Expenses On Greenfield Farm",
			want:    "Greenfield Farm",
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

func TestWsScoreTargetsDoesNotConfuseExtractionStopWords(t *testing.T) {
	tests := []struct {
		name        string
		target      wsTarget
		message     string
		wantRef     string
		wantIgnored bool
		wantMatch   bool
	}{
		{
			name:        "organic request does not match commercial target",
			target:      wsTarget{label: "Acme Commercial Farm", farmName: "Acme Commercial Farm"},
			message:     "Show expenses on Acme Organic Farm",
			wantRef:     "Acme Organic Farm",
			wantIgnored: false,
			wantMatch:   false,
		},
		{
			name:        "commercial request matches commercial target",
			target:      wsTarget{label: "Acme Commercial Farm", farmName: "Acme Commercial Farm"},
			message:     "Show expenses on Acme Commercial Farm",
			wantRef:     "Acme Commercial Farm",
			wantIgnored: false,
			wantMatch:   true,
		},
		{
			name:        "rural request does not match urban target",
			target:      wsTarget{label: "Acme Urban Farm", farmName: "Acme Urban Farm"},
			message:     "Show expenses on Acme Rural Farm",
			wantRef:     "Acme Rural Farm",
			wantIgnored: false,
			wantMatch:   false,
		},
		{
			name:        "generic organic farm practices does not route to organic acres farm",
			target:      wsTarget{label: "Organic Acres Farm", farmName: "Organic Acres Farm"},
			message:     "How do I improve my organic farm practices?",
			wantRef:     "",
			wantIgnored: true,
			wantMatch:   false,
		},
		{
			name:        "title-cased small organic farm does not route to organic acres farm",
			target:      wsTarget{label: "Organic Acres Farm", farmName: "Organic Acres Farm"},
			message:     "Show expenses on Small Organic Farm",
			wantRef:     "Small Organic Farm",
			wantIgnored: false,
			wantMatch:   false,
		},
		{
			name:        "lowercase small organic farm ignored without routing to organic acres farm",
			target:      wsTarget{label: "Organic Acres Farm", farmName: "Organic Acres Farm"},
			message:     "Show expenses on small organic farm",
			wantRef:     "",
			wantIgnored: true,
			wantMatch:   false,
		},
		{
			name:        "partial fallback still works when no generic phrase was ignored",
			target:      wsTarget{label: "Organic Acres Farm", farmName: "Organic Acres Farm"},
			message:     "How is Acres doing?",
			wantRef:     "",
			wantIgnored: false,
			wantMatch:   true,
		},
		{
			name:        "strong distinctive match still works after ignored generic phrase",
			target:      wsTarget{label: "Greenfield Farm", farmName: "Greenfield Farm"},
			message:     "Do not modify my farm data, just check Greenfield",
			wantRef:     "",
			wantIgnored: true,
			wantMatch:   true,
		},
		{
			name:        "no limits farm does not route to limits holdings",
			target:      wsTarget{label: "Limits Holdings", farmName: "Limits Holdings"},
			message:     "Check No Limits Farm",
			wantRef:     "No Limits Farm",
			wantIgnored: false,
			wantMatch:   false,
		},
		{
			name:        "all seasons farm does not route to seasons holdings",
			target:      wsTarget{label: "Seasons Holdings", farmName: "Seasons Holdings"},
			message:     "Check All Seasons Farm",
			wantRef:     "All Seasons Farm",
			wantIgnored: false,
			wantMatch:   false,
		},
		{
			name:        "over the hill farm does not route to hill holdings",
			target:      wsTarget{label: "Hill Holdings", farmName: "Hill Holdings"},
			message:     "Check Over The Hill Farm",
			wantRef:     "Over The Hill Farm",
			wantIgnored: false,
			wantMatch:   false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			explicitRef, ignoredGeneric := wsExtractExplicitRefInfo(tc.message)
			if explicitRef != tc.wantRef || ignoredGeneric != tc.wantIgnored {
				t.Fatalf("wsExtractExplicitRefInfo(%q) = (%q, %v), want (%q, %v)", tc.message, explicitRef, ignoredGeneric, tc.wantRef, tc.wantIgnored)
			}
			normalized := wsNormalize(tc.message)
			tokens := wsTokenize(normalized)
			score, _ := wsScoreTargets([]wsTarget{tc.target}, normalized, tokens, explicitRef, false, ignoredGeneric)
			if tc.wantMatch && score == 0 {
				t.Fatalf("wsScoreTargets(%q vs %q) = 0, want > 0", tc.message, tc.target.label)
			}
			if !tc.wantMatch && score != 0 {
				t.Fatalf("wsScoreTargets(%q vs %q) = %d, want 0", tc.message, tc.target.label, score)
			}
		})
	}
}

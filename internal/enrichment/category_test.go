package enrichment

import "testing"

func TestNormalizeCategory(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "canonical phishing",
			input: "phishing",
			want:  "phishing",
		},
		{
			name:  "underscore in contentinjection",
			input: "content_injection",
			want:  "contentinjection",
		},
		{
			name:  "missspelling exploitpublicfacingapplication",
			input: "explaoit-public facing",
			want:  "exploitpublicfacingapplication",
		},
		{
			name:    "unknown category",
			input:   "droppedfromplane",
			want:    "",
			wantErr: true,
		},
		{
			name:    "unknown misspelling phishing",
			input:   "fish blub",
			want:    "",
			wantErr: true,
		},
		{
			name:    "empty string",
			input:   "",
			want:    "",
			wantErr: true,
		},
		{
			name:    "whitespace string",
			input:   "     ",
			want:    "",
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := NormalizeCategory(test.input)
			if (err != nil) != test.wantErr {
				t.Fatalf("wantErr = %t, got error = %v", test.wantErr, err)
			}
			if got != test.want {
				t.Fatalf("Expected %+v, got %+v", test.want, got)
			}
		})
	}
}

package runner

import "testing"

func TestApplyPathParams(t *testing.T) {
	tests := []struct {
		name   string
		rawURL string
		values map[string]string
		want   string
	}{
		{
			name:   "colon param",
			rawURL: "https://api.example.com/users/:id/profile",
			values: map[string]string{"id": "42"},
			want:   "https://api.example.com/users/42/profile",
		},
		{
			name:   "brace param",
			rawURL: "https://api.example.com/users/{id}/profile",
			values: map[string]string{"id": "42"},
			want:   "https://api.example.com/users/42/profile",
		},
		{
			name:   "mixed params and port preserved",
			rawURL: "http://localhost:8080/orgs/:org/repos/{repo}?tab=code",
			values: map[string]string{"org": "acme", "repo": "pendulum"},
			want:   "http://localhost:8080/orgs/acme/repos/pendulum?tab=code",
		},
		{
			name:   "escapes spaces and slashes",
			rawURL: "https://api.example.com/items/:name",
			values: map[string]string{"name": "a/b c"},
			want:   "https://api.example.com/items/a%2Fb%20c",
		},
		{
			name:   "ignores template var and helper tokens",
			rawURL: "{{baseUrl}}/items/:id/{[uuid]}?ref={{token}}",
			values: map[string]string{"baseUrl": "NOPE", "uuid": "NOPE", "id": "99"},
			want:   "{{baseUrl}}/items/99/{[uuid]}?ref={{token}}",
		},
		{
			name:   "leaves missing or empty params untouched",
			rawURL: "https://api.example.com/users/:id/posts/{postId}",
			values: map[string]string{"id": "", "other": "x"},
			want:   "https://api.example.com/users/:id/posts/{postId}",
		},
		{
			name:   "does not touch query string matching syntax",
			rawURL: "https://api.example.com/search?filter={type}&path=/:id",
			values: map[string]string{"type": "book", "id": "7"},
			want:   "https://api.example.com/search?filter={type}&path=/:id",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ApplyPathParams(tc.rawURL, tc.values)
			if got != tc.want {
				t.Fatalf("ApplyPathParams(%q) = %q, want %q", tc.rawURL, got, tc.want)
			}
		})
	}
}

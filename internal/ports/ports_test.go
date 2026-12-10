package ports

import (
	"reflect"
	"strings"
	"testing"
)

func TestOwned(t *testing.T) {
	env := map[string]string{"PORT": "3000", "DB_PORT": "5432", "DB_HOST": "localhost", "SMTP_PORT": "587",
		"SMTP_HOST": "smtp.sendgrid.net", "SUPPORT": "1", "REDIS_PORT": "abc", "VITE_HMR": "24678",
		"API_PORT": "4000", "API_HOST": "0.0.0.0", "REPORT": "9", "DB_PORTS": "9"}

	got := Owned(env, []string{"VITE_HMR"}, nil)
	want := map[string]int{"PORT": 3000, "DB_PORT": 5432, "VITE_HMR": 24678, "API_PORT": 4000}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Owned(extra VITE_HMR) = %v, want %v", got, want)
	}

	skipped := Owned(env, nil, []string{"PORT"})
	if _, ok := skipped["PORT"]; ok {
		t.Errorf("skip_keys PORT still owned: %v", skipped)
	}
	if _, ok := skipped["VITE_HMR"]; ok {
		t.Errorf("VITE_HMR owned without extra_keys: %v", skipped)
	}
}

func TestOwnedIPv6LoopbackIsLocal(t *testing.T) {
	got := Owned(map[string]string{"DB_PORT": "5432", "DB_HOST": "::1", "PORT": "3000", "HOST": "::", "X_PORT": "1", "X_HOST": "2001:db8::1"}, nil, nil)
	if want := map[string]int{"DB_PORT": 5432, "PORT": 3000}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestOwnedEmptyHostIsLocal(t *testing.T) {
	got := Owned(map[string]string{"DB_PORT": "5432", "DB_HOST": "", "R_PORT": "6379", "R_HOST": "  "}, nil, nil)
	if want := map[string]int{"DB_PORT": 5432, "R_PORT": 6379}; !reflect.DeepEqual(got, want) {
		t.Errorf("empty *_HOST must count as absent: got %v", got)
	}
}

// libpq's PGPORT/PGHOST follow the same local-host rule as DB_PORT/DB_HOST; "XPGPORT" is still not a port key.
func TestOwnedPGPORT(t *testing.T) {
	if got := Owned(map[string]string{"PGPORT": "5432", "PGHOST": "localhost", "XPGPORT": "1"}, nil, nil); !reflect.DeepEqual(got, map[string]int{"PGPORT": 5432}) {
		t.Errorf("local: got %v", got)
	}
	if got := Owned(map[string]string{"PGPORT": "5432", "PGHOST": "db.example.com"}, nil, nil); len(got) != 0 {
		t.Errorf("remote PGHOST: got %v", got)
	}
}

func TestOwnedHostDockerInternalIsLocal(t *testing.T) {
	got := Owned(map[string]string{"DB_PORT": "5432", "DB_HOST": "host.docker.internal"}, nil, nil)
	if want := map[string]int{"DB_PORT": 5432}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestShift(t *testing.T) {
	if got, err := Shift(3000, 1); err != nil || got != 3100 {
		t.Errorf("Shift(3000,1) = %d, %v; want 3100", got, err)
	}
	if got, err := Shift(5432, 2); err != nil || got != 5632 {
		t.Errorf("Shift(5432,2) = %d, %v; want 5632", got, err)
	}
	if _, err := Shift(65500, 1); err == nil {
		t.Error("Shift(65500,1) want error, got nil")
	} else if !strings.Contains(err.Error(), "port 65500 + slot 1 exceeds 65535") {
		t.Errorf("Shift(65500,1) error = %q", err)
	}
}

func TestShiftURLs(t *testing.T) {
	b := map[int]bool{5432: true, 4000: true}
	cases := []struct {
		in   string
		slot int
		want string
	}{
		{"postgres://u:p@localhost:5432/db", 1, "postgres://u:p@localhost:5532/db"},
		{"http://127.0.0.1:4000/api", 2, "http://127.0.0.1:4200/api"},
		{"redis://localhost:6379", 1, "redis://localhost:6379"},
		{"https://example.com:5432", 1, "https://example.com:5432"},
		{"a=localhost:5432,b=0.0.0.0:4000", 1, "a=localhost:5532,b=0.0.0.0:4100"},
		{"notlocalhost:5432", 1, "notlocalhost:5432"},
		{"my-localhost:5432 x.localhost:5432", 1, "my-localhost:5432 x.localhost:5432"},
		{"postgres://u:p@[::1]:5432/db", 1, "postgres://u:p@[::1]:5532/db"},
		{"http://[::]:4000 http://[2001:db8::1]:4000", 1, "http://[::]:4100 http://[2001:db8::1]:4000"},
		// A container reaches a port published on the host as host.docker.internal.
		{"http://host.docker.internal:4000/api", 1, "http://host.docker.internal:4100/api"},
		{"http://host.docker.internal:6379 http://my.host.docker.internal:4000 http://nothost.docker.internal:4000", 1,
			"http://host.docker.internal:6379 http://my.host.docker.internal:4000 http://nothost.docker.internal:4000"},
	}
	for _, c := range cases {
		got, err := ShiftURLs(c.in, b, c.slot)
		if err != nil {
			t.Errorf("ShiftURLs(%q) error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ShiftURLs(%q, slot %d) = %q, want %q", c.in, c.slot, got, c.want)
		}
	}
}

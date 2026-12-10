package envfile

import "testing"

func check(t *testing.T, got []byte, want string) {
	t.Helper()
	if string(got) != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestSetInPlaceKeepsStyle(t *testing.T) {
	f := Parse([]byte("# web\nexport PORT=\"3000\" # dev\n"))
	f.Set("PORT", "3100")
	check(t, f.Bytes(), "# web\nexport PORT=\"3100\" # dev\n")
}

func TestSetUnquotedKeepsComment(t *testing.T) {
	f := Parse([]byte("A=1   # note\nB='x'\nC=\n"))
	f.Set("A", "2")
	f.Set("B", "y")
	f.Set("C", "z")
	check(t, f.Bytes(), "A=2   # note\nB='y'\nC=z\n")
}

func TestSetMissingGoesToManagedBlock(t *testing.T) {
	f := Parse([]byte("A=1\n"))
	f.Set("B", "2")
	f.Set("C", "3")
	f.Set("B", "4")
	check(t, f.Bytes(), "A=1\n\n# >>> treenv\nB=4\nC=3\n# <<< treenv\n")
}

func TestExistingBlockRewrittenInPlace(t *testing.T) {
	f := Parse([]byte("A=1\n# >>> treenv\nB=2\n# <<< treenv\nZ=9\n"))
	f.Set("B", "5")
	f.Set("C", "6")
	check(t, f.Bytes(), "A=1\n# >>> treenv\nB=5\nC=6\n# <<< treenv\nZ=9\n")
}

func TestNoFinalNewline(t *testing.T) {
	in := "A=1"
	check(t, Parse([]byte(in)).Bytes(), in)
	f := Parse([]byte(in))
	f.Set("B", "2")
	check(t, f.Bytes(), "A=1\n\n# >>> treenv\nB=2\n# <<< treenv\n")
}

func TestRoundTripAndCRLF(t *testing.T) {
	in := "# c\r\n\r\nA=1\r\nB='x y' # z\r\n"
	f := Parse([]byte(in))
	check(t, f.Bytes(), in)
	f.Set("A", "2")
	f.Set("N", "7")
	check(t, f.Bytes(), "# c\r\n\r\nA=2\r\nB='x y' # z\r\n\r\n# >>> treenv\r\nN=7\r\n# <<< treenv\r\n")
}

func TestIdempotentSet(t *testing.T) {
	f := Parse([]byte("A=1\n"))
	f.Set("A", "2")
	f.Set("B", "3")
	first := string(f.Bytes())
	f.Set("A", "2")
	f.Set("B", "3")
	check(t, f.Bytes(), first)
}

func TestDuplicateKeys(t *testing.T) {
	f := Parse([]byte("A=1\nA=2\n"))
	if v, ok := f.Get("A"); !ok || v != "2" {
		t.Fatalf("Get = %q, %v", v, ok)
	}
	f.Set("A", "3")
	check(t, f.Bytes(), "A=3\nA=3\n")
}

func TestEmptyInput(t *testing.T) {
	f := Parse(nil)
	f.Set("X", "1")
	check(t, f.Bytes(), "# >>> treenv\nX=1\n# <<< treenv\n")
}

func TestGetMapAndGarbage(t *testing.T) {
	in := "  # c\nnot a key\n=x\n1A=b\n export  A.B = \"q r\" # t\nS='s'\nE=\n"
	f := Parse([]byte(in))
	check(t, f.Bytes(), in)
	m := f.Map()
	want := map[string]string{"A.B": "q r", "S": "s", "E": ""}
	if len(m) != len(want) {
		t.Fatalf("map = %v", m)
	}
	for k, v := range want {
		if m[k] != v {
			t.Fatalf("map[%s] = %q, want %q (%v)", k, m[k], v, m)
		}
	}
	if _, ok := f.Get("nope"); ok {
		t.Fatal("Get(nope) should be absent")
	}
}

func TestEmptyValueWithComment(t *testing.T) {
	f := Parse([]byte("A= # c\nB=x\t# d\n"))
	if v, _ := f.Get("A"); v != "" {
		t.Fatalf("A = %q", v)
	}
	f.Set("A", "1")
	f.Set("B", "2")
	check(t, f.Bytes(), "A=1 # c\nB=2\t# d\n")
}

func TestBOMFirstLine(t *testing.T) {
	const in = "\xef\xbb\xbfPORT=3000\nX=1\n"
	f := Parse([]byte(in))
	check(t, f.Bytes(), in)
	if v, ok := f.Get("PORT"); !ok || v != "3000" {
		t.Fatalf("Get(PORT) = %q, %v", v, ok)
	}
	f.Set("PORT", "3100")
	check(t, f.Bytes(), "\xef\xbb\xbfPORT=3100\nX=1\n")
	if g := Parse([]byte("X=1\n\xef\xbb\xbfPORT=3000\n")); g.Map()["PORT"] != "" {
		t.Error("a BOM is only stripped on the first line")
	}
}

// Values copied from quoted lines keep their quotes when appended: unquoted, dotenv cuts
// "p#w" at "#" and a shell runs '$(cmd)'.
func TestSetQuotedAppends(t *testing.T) {
	src := Parse([]byte("URL=\"postgres://u:p#w@localhost:5432/db\"\nCMD='$(id)'\nP=1\n"))
	f := Parse(nil)
	for _, k := range []string{"URL", "CMD", "P"} {
		v, _ := src.Get(k)
		f.SetQuoted(k, v, src.Quote(k))
	}
	check(t, f.Bytes(), "# >>> treenv\nURL=\"postgres://u:p#w@localhost:5432/db\"\nCMD='$(id)'\nP=1\n# <<< treenv\n")
	if got, _ := f.Get("URL"); got != "postgres://u:p#w@localhost:5432/db" {
		t.Errorf("URL round trip = %q", got)
	}
	// An existing line keeps its own quote.
	g := Parse([]byte("URL=x\n"))
	g.SetQuoted("URL", "y", `"`)
	check(t, g.Bytes(), "URL=y\n")
}

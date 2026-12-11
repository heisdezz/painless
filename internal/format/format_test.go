package format

import "testing"

func TestBytes(t *testing.T) {
	cases := map[uint64]string{
		0:       "0 B",
		512:     "512 B",
		1536:    "1.5 KB",
		2048:    "2.0 KB",
		1 << 30: "1.0 GB",
		2 << 40: "2.0 TB",
	}
	for in, want := range cases {
		if got := Bytes(in); got != want {
			t.Errorf("Bytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestBytesWhole(t *testing.T) {
	if got := BytesWhole(512); got != "512 B" {
		t.Errorf("BytesWhole(512) = %q", got)
	}
	if got := BytesWhole(1000204886016); got != "932 GB" {
		t.Errorf("BytesWhole(932GB) = %q, want %q", got, "932 GB")
	}
}

func TestBytesIEC(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.0 KiB"},
		{1536, "1.5 KiB"},
		{5 * 1024 * 1024, "5.0 MiB"},
	}
	for _, tc := range cases {
		if got := BytesIEC(tc.in); got != tc.want {
			t.Errorf("BytesIEC(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDuration(t *testing.T) {
	if got := Duration(5); got != "0:05" {
		t.Errorf("Duration(5) = %q", got)
	}
	if got := Duration(125); got != "2:05" {
		t.Errorf("Duration(125) = %q", got)
	}
	if got := DurationMMSS(125); got != "02:05" {
		t.Errorf("DurationMMSS(125) = %q", got)
	}
}

func TestBaseNameAndMimeSubtype(t *testing.T) {
	if got := BaseName(`photos\trip\cat.jpg`); got != "cat.jpg" {
		t.Errorf("BaseName backslash = %q", got)
	}
	if got := BaseName("cat.jpg"); got != "cat.jpg" {
		t.Errorf("BaseName bare = %q", got)
	}
	if got := MimeSubtype("image/jpeg"); got != "jpeg" {
		t.Errorf("MimeSubtype = %q", got)
	}
}

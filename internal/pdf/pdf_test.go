package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"maps"
	"os"
	"strings"
	"testing"
)

// The fixtures are a sheet of this writer, filled and saved by other programs (font files removed):
// pikepdf/qpdf with object streams and NeedAppearances, pypdf with two incremental updates (one value only as
// rich text), and poppler, which rewrites the file and drops the information dictionary.
var filled = map[string]string{"1": "370,5 b", "2": "~ 196", "3": "Küche (ü) €", "notes": "Zeile eins\nZeile zwei"}

func TestReadFilesOfOtherPrograms(t *testing.T) {
	for file, keywords := range map[string]string{
		"qpdf-objstm.pdf": "aufmass-sheet:abc:x", "pypdf-inc2.pdf": "aufmass-sheet:abc:x", "poppler.pdf": "",
	} {
		data, err := os.ReadFile("testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Read(data)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if !maps.Equal(got.Fields, filled) || got.Keywords != keywords || got.Ink || got.Pages != 1 {
			t.Errorf("%s: %q %q ink=%v pages=%d", file, got.Fields, got.Keywords, got.Ink, got.Pages)
		}
	}
}

func sample(t testing.TB) []byte {
	d, err := New(595, 842)
	if err != nil {
		t.Fatal(err)
	}
	d.Title, d.Keywords = "Küche (1)", "nosquare-sheet:abc:x"
	p := d.AddPage()
	p.Text(d, 10, 800, "Größe ≈ 370 (Wände) \\", Bold, 12, Color{}, Center, 100)
	p.TextField(Field{Name: "1", Tooltip: "Höhe", X: 10, Y: 700, W: 90, H: 25, MaxLen: 32})
	d.AddPage().TextField(Field{Name: "notes", X: 10, Y: 700, W: 90, H: 50, MaxLen: 500, Multiline: true})
	var out bytes.Buffer
	if err := d.Write(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestWriteIsReadBackAndRepeatable(t *testing.T) {
	data := sample(t)
	if !bytes.Equal(data, sample(t)) {
		t.Error("two writes of the same content differ")
	}
	got, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got.Fields, map[string]string{"1": "", "notes": ""}) || got.Keywords != "nosquare-sheet:abc:x" || got.Pages != 2 {
		t.Errorf("%q %q %d", got.Fields, got.Keywords, got.Pages)
	}
}

func TestHandDrawnAnnotationIsSeen(t *testing.T) {
	update := "99 0 obj <</Type /Annot /Subtype /Ink>> endobj\n" +
		"100 0 obj <</Type /Catalog /Pages 101 0 R>> endobj\n101 0 obj <</Type /Pages /Kids [102 0 R]>> endobj\n" +
		"102 0 obj <</Type /Page /Annots [99 0 R]>> endobj\ntrailer <</Root 100 0 R>>\n"
	got, err := Read([]byte("%PDF-1.7\n" + update))
	if err != nil || !got.Ink || len(got.Fields) != 0 || got.Pages != 1 {
		t.Errorf("%+v %v", got, err)
	}
}

func TestRefusals(t *testing.T) {
	bomb := &bytes.Buffer{}
	z := zlib.NewWriter(bomb)
	zeros := make([]byte, 1<<20)
	for range 100 {
		if _, err := z.Write(zeros); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"text":      {[]byte("hello"), ErrNotPDF},
		"empty":     {[]byte("%PDF-1.7\n"), ErrNotPDF},
		"encrypted": {[]byte("%PDF-1.7\ntrailer <</Root 1 0 R /Encrypt 2 0 R>>"), ErrEncrypted},
		"huge":      {append([]byte("%PDF-1.7\n"), make([]byte, maxFile)...), ErrTooLarge},
		"bomb": {append(append([]byte("%PDF-1.7\n1 0 obj <</Type /ObjStm /N 1 /First 4 /Filter /FlateDecode>> stream\n"),
			bomb.Bytes()...), "\nendstream endobj"...), ErrTooLarge},
		"deep": {[]byte("%PDF-1.7\n1 0 obj " + strings.Repeat("[", 1<<20)), ErrNotPDF},
		"loop": {[]byte("%PDF-1.7\n1 0 obj 1 0 R endobj trailer <</Root 1 0 R>>"), ErrNotPDF},
	} {
		if _, err := Read(c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}

func FuzzRead(f *testing.F) {
	for _, file := range []string{"qpdf-objstm.pdf", "pypdf-inc2.pdf", "poppler.pdf"} {
		data, err := os.ReadFile("testdata/" + file)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add(sample(f)[:2000])
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Read(data)
	})
}

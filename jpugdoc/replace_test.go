package jpugdoc

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestRep_matchReplace(t *testing.T) {
	type fields struct {
		catalogs []Catalog
		vTag     string
		update   bool
		prompt   bool
		similar  int
	}
	type args struct {
		src []byte
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   []byte
	}{
		{
			name: "Test matchReplace1",
			fields: fields{
				catalogs: []Catalog{
					{
						en: "This is a test.",
						ja: "これはテストです。",
					},
				},
			},
			args: args{
				src: []byte("This is a test.\n"),
			},
			want: []byte(`<!--
This is a test.
-->
これはテストです。
`),
		},
		{
			name: "no replace",
			fields: fields{
				catalogs: []Catalog{
					{
						en: "This is a test.",
						ja: "これはテストです。",
					},
				},
			},
			args: args{
				src: []byte("That is a test.\n"),
			},
			want: []byte("That is a test.\n"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := Rep{
				catalogs: tt.fields.catalogs,
				vTag:     tt.fields.vTag,
				update:   tt.fields.update,
				prompt:   tt.fields.prompt,
				similar:  tt.fields.similar,
			}
			if got := rep.matchReplace(tt.args.src); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Rep.matchReplace() = \n%v\nwant \n%v\n", string(got), string(tt.want))
			}
		})
	}
}

func TestRep_matchReplaceCommonSkipsCommentedText(t *testing.T) {
	rep := Rep{
		catalogs: []Catalog{
			{
				en: "First line.\nCommon phrase.",
				ja: "翻訳文",
			},
		},
		common: regCompile(Catalogs{
			{
				en: "Common phrase.",
				ja: "共通訳",
			},
		}),
	}
	src := []byte("First line.\nCommon phrase.\n")
	want := []byte("<!--\nFirst line.\nCommon phrase.\n-->\n翻訳文\n")

	if got := rep.matchReplace(src); !reflect.DeepEqual(got, want) {
		t.Errorf("Rep.matchReplace() = \n%s\nwant \n%s\n", string(got), string(want))
	}
}

func TestBlockReplaceUlinkPreservesLinkLines(t *testing.T) {
	rep := Rep{
		similar: 1,
		mt:      100,
		catalogs: []Catalog{
			{
				en: "Reject calls from SQL to functions that take or return type <type>internal</type> (Tom Lane)",
				ja: "SQLから<type>internal</type>型を取る、または返す関数の呼び出しを拒否します。(Tom Lane)",
			},
		},
	}
	src := "<para>\n" +
		"  Reject calls from SQL to functions that take or return\n" +
		"  type <type>internal</type> (Tom Lane)\n" +
		"  \n" +
		"  <ulink url=\"&commit_baseurl;eb9e55297\">&sect;</ulink>\n" +
		"  <ulink url=\"&commit_baseurl;83d0a083f\">&sect;</ulink>\n" +
		" </para>"

	got := rep.blockReplace(src)
	before, _, ok := strings.Cut(got, "\n-->")
	if !ok {
		t.Fatalf("blockReplace() output has no comment end:\n%s", got)
	}
	if got == src {
		t.Fatal("blockReplace() did not replace the matching paragraph")
	}
	if strings.HasSuffix(before, "\n  ") {
		t.Errorf("comment contains a trailing whitespace-only line:\n%s", got)
	}
	linkLines := "  <ulink url=\"&commit_baseurl;eb9e55297\">&sect;</ulink>\n" +
		"  <ulink url=\"&commit_baseurl;83d0a083f\">&sect;</ulink>\n </para>"
	if n := strings.Count(got, "<ulink"); n != 2 {
		t.Errorf("ulink count = %d, want 2:\n%s", n, got)
	}
	if n := strings.Count(got, "</para>"); n != 1 {
		t.Errorf("</para> count = %d, want 1:\n%s", n, got)
	}
	if !strings.HasSuffix(got, linkLines) {
		t.Errorf("ulink lines changed or moved:\n%s", got)
	}
}

func TestBlockReplaceAuthorInSimilarTranslation(t *testing.T) {
	const en = "Issue a warning after successful MD5 password authentication (Nathan Bossart)"
	const src = "<para>\n" +
		"  Issue a warning after successful MD5 password authentication\n" +
		"  (Nathan Bossart)\n" +
		"  <ulink url=\"&commit_baseurl;123\">&sect;</ulink>\n" +
		"</para>"
	tests := []struct {
		name      string
		catalogEn string
		catalogJa string
		wantText  string
		wantMT    bool
	}{
		{
			name:      "matching author",
			catalogEn: en,
			catalogJa: "警告を発行します。\n(Nathan\n  Bossart)  ",
			wantText:  "警告を発行します。",
		},
		{
			name:      "matching author with machine translation",
			catalogEn: "Issue a warning after successful password authentication (Nathan Bossart)",
			catalogJa: "警告を発行します。(Nathan Bossart)",
			wantText:  "警告を発行します。",
			wantMT:    true,
		},
		{
			name:      "different author remains",
			catalogEn: en,
			catalogJa: "警告を発行します。(Tom Lane)",
			wantText:  "警告を発行します。(Tom Lane)",
		},
		{
			name:      "no author in translation",
			catalogEn: en,
			catalogJa: "警告を発行します。",
			wantText:  "警告を発行します。",
		},
		{
			name:      "translation contains only the author",
			catalogEn: en,
			catalogJa: "(Nathan Bossart)",
			wantText:  "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := Rep{
				similar: 1,
				mt:      100,
				catalogs: []Catalog{{
					en: tt.catalogEn,
					ja: tt.catalogJa,
				}},
			}
			got := rep.blockReplace(src)
			_, translated, ok := strings.Cut(got, "-->\n")
			if !ok {
				t.Fatalf("blockReplace() output has no translated section:\n%s", got)
			}
			if !strings.Contains(translated, tt.wantText) {
				t.Errorf("translation missing %q:\n%s", tt.wantText, translated)
			}
			if n := strings.Count(translated, "(Nathan Bossart)"); n != 1 {
				t.Errorf("author count = %d, want 1:\n%s", n, translated)
			}
			if hasMT := strings.Contains(translated, "《機械翻訳》"); hasMT != tt.wantMT {
				t.Errorf("machine translation present = %t, want %t:\n%s", hasMT, tt.wantMT, translated)
			}
			if strings.Contains(translated, "(Nathan\n") {
				t.Errorf("multiline author remains in translation:\n%s", translated)
			}
			if !tt.wantMT && !strings.HasPrefix(translated, tt.wantText+"\n(Nathan Bossart)\n") {
				t.Errorf("unexpected translation:\n%s", translated)
			}
			if tt.wantMT && !strings.Contains(translated, tt.wantText+"\n《機械翻訳》") {
				t.Errorf("author was not removed before machine translation:\n%s", translated)
			}
		})
	}
}

func TestBlockReplaceCVELineExcluded(t *testing.T) {
	rep := Rep{
		similar: 1,
		mt:      100,
		catalogs: []Catalog{
			{
				en: "Fix a bug in the parser.",
				ja: "パーサのバグを修正します。",
			},
		},
	}
	src := "<para>\n" +
		"      Fix a bug in the parser.\n" +
		"      (CVE-2026-6472)\n" +
		"     </para>"

	got := rep.blockReplace(src)
	if got == src {
		t.Fatal("blockReplace() did not replace the paragraph")
	}
	if !strings.HasSuffix(got, "\n      (CVE-2026-6472)\n     </para>") {
		t.Errorf("CVE line changed or moved:\n%s", got)
	}
	if n := strings.Count(got, "CVE-2026-6472"); n != 1 {
		t.Errorf("CVE count = %d, want 1:\n%s", n, got)
	}
	if before, _, _ := strings.Cut(got, "-->"); strings.Contains(before, "CVE-") {
		t.Errorf("CVE line is inside the comment:\n%s", got)
	}
}

func TestRep_findSimilar(t *testing.T) {
	type fields struct {
		catalogs []Catalog
		vTag     string
		update   bool
		similar  int
		mt       int
		prompt   bool
	}
	type args struct {
		enStr string
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   string
		want1  float64
	}{
		{
			name: "Test findSimilar1",
			fields: fields{
				catalogs: []Catalog{
					{
						en: "This is a test.",
						ja: "これはテストです。",
					},
				},
				similar: 50,
			},
			args: args{
				enStr: "This is a test1.",
			},
			want:  "これはテストです。",
			want1: 50,
		},
		{
			name: "Test findSimilarMatch",
			fields: fields{
				catalogs: []Catalog{
					{
						en: "This is a test.",
						ja: "《マッチ度 99》これはテストです。",
					},
				},
				similar: 50,
			},
			args: args{
				enStr: "This is a test.",
			},
			want:  "これはテストです。",
			want1: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := &Rep{
				catalogs: tt.fields.catalogs,
				vTag:     tt.fields.vTag,
				update:   tt.fields.update,
				similar:  tt.fields.similar,
				mt:       tt.fields.mt,
				prompt:   tt.fields.prompt,
			}
			got, got1 := rep.findSimilar(tt.args.enStr)
			if got != tt.want {
				t.Errorf("Rep.findSimilar() got = %v, want %v", got, tt.want)
			}
			if got1 < tt.want1 {
				t.Errorf("Rep.findSimilar() got1 = %v, want %v", got1, tt.want1)
			}
		})
	}
}

func TestMatchCommon(t *testing.T) {
	tests := []struct {
		name    string
		src     []byte
		catalog Catalog
		want    []byte
	}{
		{
			name: "Match and replace text",
			src:  []byte("   This is a test.\nAnother line."),
			catalog: Catalog{
				en:        "This is a test.",
				ja:        " 新しいテキスト",
				commonReg: regexp.MustCompile(`(?s)(\s*)This is a test.\n`),
			},
			want: []byte("   <!--\nThis is a test.\n-->\n 新しいテキスト\nAnother line."),
		},
		{
			name: "No match, no replacement",
			src:  []byte("No matching text here.\nAnother line."),
			catalog: Catalog{
				en:        "This is a test.",
				ja:        "新しいテキスト",
				commonReg: regexp.MustCompile(`(?s)(\s*)This is a test.\n`),
			},
			want: []byte("No matching text here.\nAnother line."),
		},
		{
			name: "Multiple matches",
			src:  []byte("This is a test.\nThis is a test.\nAnother line."),
			catalog: Catalog{
				en:        "This is a test.",
				ja:        "新しいテキスト",
				commonReg: regexp.MustCompile(`(?s)(\s*)This is a test.\n`),
			},
			want: []byte("<!--\nThis is a test.\n-->\n新しいテキスト\n<!--\nThis is a test.\n-->\n新しいテキスト\nAnother line."),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := matchCommon(tt.src, tt.catalog)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("matchCommon() = \n%s, want \n%s", string(got), string(tt.want))
			}
		})
	}
}

package data

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSQLDollarQuoteEnd(t *testing.T) {
	cases := []struct {
		name string
		s    string
		i    int
		want int
	}{
		{"tagged", `$tx$a, b$tx$ rest`, 0, 11},
		{"empty tag", `$$a, b$$`, 0, 7},
		{"other tag inside", `$a$x $b$ y$a$`, 0, 12},
		{"not a quote: positional param", `$1, $2`, 0, -1},
		{"not a quote: identifier char before", `foo$tx$`, 3, -1},
		{"not a dollar", `abc`, 0, -1},
		{"unterminated runs to end", `$tx$abc`, 0, 6},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, sqlDollarQuoteEnd(tc.s, tc.i))
		})
	}
}

func TestCatalogSQLParsers_DollarQuoting(t *testing.T) {
	stmt := `INSERT INTO public."AIModel" (id, name, description) VALUES ('m1', $tx$Model, it's "fast"$tx$, $$a; b (c$$);` +
		"\n-- trailing comment\nSELECT 1;"

	body := stripSQLCommentsAware(stmt + "\nSELECT $x$ -- kept $x$;")
	require.Contains(t, body, "-- kept", "comment markers inside dollar quotes are text")

	stmts := splitCatalogSQLStatements(stripSQLCommentsAware(stmt))
	require.Len(t, stmts, 2)

	open := len(`INSERT INTO public."AIModel" (id, name, description) VALUES `)
	closeIdx, err := findCatalogMatchingParen(stmts[0], open)
	require.NoError(t, err)
	require.Equal(t, len(stmts[0])-1, closeIdx)

	vals := splitCatalogTopLevelCSV(stmts[0][open+1 : closeIdx])
	require.Len(t, vals, 3)
	got, ok := parseSQLStringExpr(vals[1])
	require.True(t, ok)
	require.Equal(t, `Model, it's "fast"`, got)
	got, ok = parseSQLStringExpr(vals[2])
	require.True(t, ok)
	require.Equal(t, "a; b (c", got)

	require.Equal(t, -1, findKeywordOutsideStrings(`$tx$ WHERE $tx$ x`, "WHERE"))
	require.True(t, hasBalancedDelims(`$tx$ ( case $tx$`))
	require.Equal(t, []int(nil), findCaseTopLevelKeywords(`$tx$ WHEN $tx$`, "WHEN"))
	require.Len(t, splitOnTopLevelKeyword(`a AND $tx$ AND $tx$`, "AND"), 2)
	_, _, _, found := splitAtLastTopLevelOp(`$tx$a = b$tx$`, []string{"="})
	require.False(t, found)

	require.Len(t, splitSQLStatements0019(`SELECT $tx$a;b$tx$; SELECT 2`), 2)
	require.Len(t, splitTopLevelCSV0019(`'a', $tx$b, c$tx$`), 2)
}

package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeCSVCell_EscapesFormulaPrefixes(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`=CMD("calc")`, `'=CMD("calc")`},
		{`+1+2`, `'+1+2`},
		{`-2+3`, `'-2+3`},
		{`@SUM(A1:A2)`, `'@SUM(A1:A2)`},
		{"\tcmd", "'\tcmd"},
		{"\rcmd", "'\rcmd"},
		{"-12.5", "-12.5"},
		{"+7", "+7"},
		{"-1e5", "-1e5"},
		{"-Inf", "'-Inf"},
		{"plain", "plain"},
		{"", ""},
		{"a=b", "a=b"},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, SanitizeCSVCell(tc.in), "input=%q", tc.in)
	}
}

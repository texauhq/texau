package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

func TestIdentifyEmailType_PersonalAndCompanyDomains(t *testing.T) {
	const personal, company, education = "personal", "company", "education"
	for address, want := range map[string]string{
		// Mail brands on any country ending of one or two labels.
		"a@yahoo.co.in": personal, "a@yahoo.in": personal, "a@yahoo.co.jp": personal, "a@yahoo.com.vn": personal,
		"a@outlook.in": personal, "a@outlook.com.br": personal, "a@live.nl": personal, "a@live.co.uk": personal,
		"a@hotmail.nl": personal, "a@msn.com": personal, "a@ymail.com": personal, "a@rocketmail.com": personal,
		"a@gmx.at": personal, "a@gmx.ch": personal, "a@protonmail.ch": personal, "a@yandex.com.tr": personal,
		"a@icloud.com": personal, "a@aol.co.uk": personal,
		// Listed providers, and the regional subdomains some of them hand out.
		"a@comcast.net": personal, "a@att.net": personal, "a@aliyun.com": personal, "a@vip.qq.com": personal,
		"a@tampabay.rr.com": personal, "a@bigpond.net.au": personal, "a@passmail.net": personal, "a@proton.me": personal,
		// Spelling.
		"A@YAHOO.CO.IN": personal, " a@gmx.at ": personal, "a@yahoo.com.": personal, "a@Comcast.net.": personal,

		"a@acme.io": company, "a@live.mycompany.com": company, "a@outlook-consulting.com": company,
		"a@yahooinc.com": company, "a@gmxgroup.io": company, "a@notcomcast.net": company,
		"a@comcast.net.example.com": company, "a@live.github.io": company, "a@yahoo.corp": company, "a@Acme.com.": company,

		"a@live.ac.uk": education,
	} {
		t.Run(address, func(t *testing.T) {
			got, err := (&service{}).IdentifyEmailType(context.Background(), &requests.IdentifyEmailTypeRequest{Email: address})
			require.NoError(t, err)
			assert.Equal(t, want == personal, got.IsLikelyPersonal, "personal")
			assert.Equal(t, want == company, got.IsLikelyCompany, "company")
			assert.Equal(t, want == education, got.IsLikelyEducation, "education")
		})
	}
}

func TestIdentifyEmailType_InvalidAddress(t *testing.T) {
	s := &service{}
	for _, address := range []string{"", "yahoo.com", "a@", "a@.", "@yahoo.com", "a@b@yahoo.com"} {
		_, err := s.IdentifyEmailType(context.Background(), &requests.IdentifyEmailTypeRequest{Email: address})
		assert.Error(t, err, address)
		personal, domain := s.classifyEmailDomain(context.Background(), address)
		assert.True(t, personal, address)
		assert.Empty(t, domain, address)
	}
}

// The domain is the organization slug, so one company must have one spelling.
func TestClassifyEmailDomain_CleansTheDomain(t *testing.T) {
	personal, domain := (&service{}).classifyEmailDomain(context.Background(), " ann@Acme.com. ")
	assert.False(t, personal)
	assert.Equal(t, "Acme.com", domain)
}

func TestIdentifyEmailProvider_CountryDomains(t *testing.T) {
	s := &service{}
	for domain, want := range map[string]string{
		"yahoo.co.in": "Yahoo", "live.nl": "Hotmail/Outlook", "protonmail.ch": "Proton Mail",
		"yandex.kz": "Yandex", "gmx.at": "Other", "live.mycompany.com": "Other",
	} {
		assert.Equal(t, want, s.identifyEmailProvider(domain), domain)
	}
}

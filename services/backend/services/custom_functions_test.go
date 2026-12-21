package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

func TestIdentifyEmailType_SharedDomainsAreIneligibleForCompanyJoin(t *testing.T) {
	s := &service{}
	for _, domain := range []string{
		"privaterelay.appleid.com", "duck.com", "mozmail.com", "simplelogin.co",
		"simplelogin.com", "anonaddy.com", "addy.io", "relay.firefox.com",
		"mx.privaterelay.appleid.com", "sub.relay.firefox.com",
		"qq.com", "163.com", "126.com", "sina.com", "naver.com", "daum.net", "hanmail.net",
		"mail.ru", "bk.ru", "inbox.ru", "list.ru", "yandex.ru", "yandex.com",
		"gmx.com", "gmx.de", "gmx.net", "web.de", "t-online.de", "orange.fr", "wanadoo.fr",
		"free.fr", "laposte.net", "libero.it", "virgilio.it", "alice.it",
		"wp.pl", "onet.pl", "interia.pl", "o2.pl", "uol.com.br", "bol.com.br", "terra.com.br",
		"rediffmail.com", "fastmail.com", "fastmail.fm", "tuta.com", "tutanota.com",
		"tutamail.com", "hey.com", "zohomail.com", "zoho.com", "mail.com", "email.com", "usa.com",
	} {
		t.Run(domain, func(t *testing.T) {
			got, err := s.IdentifyEmailType(context.Background(), &requests.IdentifyEmailTypeRequest{Email: " Member@" + domain + " "})
			require.NoError(t, err)
			require.True(t, got.IsLikelyPersonal)
			require.False(t, got.IsLikelyEducation)
			require.False(t, got.IsLikelyCompany)
		})
	}
}

func TestIdentifyEmailType_AcademicDomainsAreIneligibleForCompanyJoin(t *testing.T) {
	s := &service{}
	for _, domain := range []string{"alumni.college.edu", "school.edu.br", "college.ac.uk", "college.ac.be", "school.sch.uk", "school.ac.relay.firefox.com"} {
		t.Run(domain, func(t *testing.T) {
			got, err := s.IdentifyEmailType(context.Background(), &requests.IdentifyEmailTypeRequest{Email: "member@" + domain})
			require.NoError(t, err)
			require.True(t, got.IsLikelyEducation)
			require.False(t, got.IsLikelyPersonal)
			require.False(t, got.IsLikelyCompany)

			usesPersonalOrg, onboardingDomain := s.classifyEmailDomain(context.Background(), got.Address)
			require.True(t, usesPersonalOrg)
			require.Equal(t, domain, onboardingDomain)
		})
	}
}

func TestIdentifyEmailType_RecognizesCompanyDomains(t *testing.T) {
	s := &service{}
	for _, domain := range []string{"acme-corp.com", "notduck.com", "college.education", "duck.com.example.com"} {
		t.Run(domain, func(t *testing.T) {
			got, err := s.IdentifyEmailType(context.Background(), &requests.IdentifyEmailTypeRequest{Email: "member@" + domain})
			require.NoError(t, err)
			require.True(t, got.IsLikelyCompany)
			require.False(t, got.IsLikelyEducation)
			require.False(t, got.IsLikelyPersonal)
		})
	}
}

func TestIdentifyEmailType_InvalidEmailCannotMatchOrganizationDomain(t *testing.T) {
	s := &service{}
	usesPersonalOrg, domain := s.classifyEmailDomain(context.Background(), "member@@company.example")
	require.True(t, usesPersonalOrg)
	require.Empty(t, domain)
}

func TestRemoveExtraWhitespace_TrimsEdgesAndCollapsesInternalSpaces(t *testing.T) {
	s := &service{}
	got, err := s.RemoveExtraWhitespace(context.Background(), &requests.RemoveExtraWhitespaceRequest{
		InputText: "  Hello   Stripe   World  ",
	})
	require.NoError(t, err)
	require.Equal(t, "Hello Stripe World", got.NormalizedText)
	require.Equal(t, 8, got.CharactersRemoved)
	require.True(t, got.ChangesApplied)
}

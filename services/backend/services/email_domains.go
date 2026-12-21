package services

import (
	"context"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"golang.org/x/net/publicsuffix"
)

// mailBrands are mailbox providers that own their name under many country endings.
var mailBrands = map[string]bool{
	"yahoo": true, "hotmail": true, "outlook": true, "live": true, "msn": true, "ymail": true,
	"rocketmail": true, "gmx": true, "protonmail": true, "yandex": true, "icloud": true, "aol": true,
}

// mailDomains are the other mailbox, internet and relay providers. Their subdomains count too:
// some providers hand those out (tampabay.rr.com, mx.privaterelay.appleid.com), and nobody else
// can own one.
var mailDomains = domainSet(`
	gmail.com googlemail.com aim.com me.com mac.com proton.me pm.me ya.ru
	mail.com email.com usa.com myself.com zoho.com zohomail.com
	fastmail.com fastmail.fm inbox.com hey.com tuta.com tutanota.com tutamail.com
	hushmail.com hushmail.me runbox.com posteo.de mailfence.com disroot.org skiff.com

	privaterelay.appleid.com duck.com mozmail.com simplelogin.co simplelogin.com anonaddy.com
	addy.io relay.firefox.com passmail.net passinbox.com

	comcast.net verizon.net att.net sbcglobal.net bellsouth.net cox.net charter.net spectrum.net
	earthlink.net optonline.net frontier.com windstream.net centurylink.net juno.com netzero.net
	roadrunner.com rr.com
	shaw.ca rogers.com telus.net sympatico.ca bell.net videotron.ca
	bigpond.com bigpond.net.au optusnet.com.au iinet.net.au tpg.com.au xtra.co.nz

	btinternet.com sky.com virginmedia.com talktalk.net ntlworld.com blueyonder.co.uk
	btopenworld.com talk21.com tiscali.co.uk plusnet.com o2.co.uk eircom.net eircom.com
	web.de t-online.de freenet.de arcor.de online.de
	orange.fr wanadoo.fr free.fr sfr.fr laposte.net bbox.fr neuf.fr club-internet.fr numericable.fr
	libero.it virgilio.it alice.it tin.it tiscali.it
	telenet.be skynet.be
	hetnet.nl xs4all.nl kpnmail.nl ziggo.nl planet.nl chello.nl home.nl
	bluewin.ch hispeed.ch sunrise.ch aon.at chello.at
	telia.com bredband.net online.no mail.dk
	sapo.pt telefonica.net terra.es
	onet.pl wp.pl wp.eu interia.pl o2.pl op.pl
	seznam.cz atlas.cz centrum.cz email.cz azet.sk
	freemail.hu citromail.hu abv.bg mail.bg
	mail.ru rambler.ru bk.ru list.ru inbox.ru ukr.net bigmir.net i.ua meta.ua

	qq.com vip.qq.com 163.com 126.com 139.com 189.cn sina.com sohu.com yeah.net foxmail.com
	aliyun.com tom.com
	docomo.ne.jp softbank.ne.jp ezweb.ne.jp au.com nifty.com biglobe.ne.jp
	naver.com daum.net hanmail.net kakao.com nate.com
	uol.com.br bol.com.br terra.com.br ig.com.br globo.com r7.com
	rediffmail.com indiatimes.com sify.com vsnl.com vsnl.net

	guerrillamail.com mailinator.com throwam.com sharklasers.com guerrillamailblock.com grr.la
	tempmail.com yopmail.com dispostable.com trashmail.com maildrop.cc ltdmail.io
`)

func domainSet(list string) map[string]bool {
	set := make(map[string]bool)
	for _, domain := range strings.Fields(list) {
		set[domain] = true
	}
	return set
}

// cleanEmail drops surrounding spaces and the dots that may end a domain name.
func cleanEmail(email string) string {
	return strings.TrimRight(strings.TrimSpace(email), ".")
}

// mailBrand returns the brand of domains such as yahoo.co.in: a brand name followed by nothing
// but a country or generic ending of one or two labels. It returns "" for all other domains, so
// live.mycompany.com and live.github.io are not a mail brand.
func mailBrand(domain string) string {
	brand, ending, ok := strings.Cut(domain, ".")
	if !ok || !mailBrands[brand] || strings.Count(ending, ".") > 1 {
		return ""
	}
	// icann is false for private endings (github.io) and for endings that do not exist.
	if suffix, icann := publicsuffix.PublicSuffix(domain); !icann || suffix != ending {
		return ""
	}
	return brand
}

// identifyEmailProvider returns the name of the email provider
func (s *service) identifyEmailProvider(domain string) string {
	if s.isGmailDomain(domain) {
		return "Gmail"
	}
	if s.isHotmailDomain(domain) {
		return "Hotmail/Outlook"
	}
	if s.isYahooDomain(domain) {
		return "Yahoo"
	}
	if s.isICloudDomain(domain) {
		return "iCloud"
	}
	if s.isProtonDomain(domain) {
		return "Proton Mail"
	}
	if s.isYandexDomain(domain) {
		return "Yandex"
	}
	if s.isEducationEmail(domain) {
		return "Education"
	}
	return "Other"
}

// isGmailDomain checks if domain is Gmail
func (s *service) isGmailDomain(domain string) bool {
	return domain == "gmail.com" || domain == "googlemail.com"
}

// isHotmailDomain checks if domain is Hotmail/Outlook
func (s *service) isHotmailDomain(domain string) bool {
	switch mailBrand(domain) {
	case "hotmail", "outlook", "live", "msn":
		return true
	}
	return false
}

// isYahooDomain checks if domain is Yahoo
func (s *service) isYahooDomain(domain string) bool {
	switch mailBrand(domain) {
	case "yahoo", "ymail", "rocketmail":
		return true
	}
	return false
}

// isICloudDomain checks if domain is iCloud
func (s *service) isICloudDomain(domain string) bool {
	return mailBrand(domain) == "icloud" || domain == "me.com" || domain == "mac.com"
}

// isProtonDomain checks if domain is Proton Mail
func (s *service) isProtonDomain(domain string) bool {
	return mailBrand(domain) == "protonmail" || domain == "proton.me" || domain == "pm.me"
}

// isYandexDomain checks if domain is Yandex
func (s *service) isYandexDomain(domain string) bool {
	return mailBrand(domain) == "yandex" || domain == "ya.ru"
}

// isEducationEmail checks if email is from an educational institution
func (s *service) isEducationEmail(domain string) bool {
	return strings.HasSuffix(domain, ".edu") || strings.Contains(domain, ".edu.") ||
		strings.Contains(domain, ".ac.") || strings.Contains(domain, ".sch.")
}

// isPersonalEmail reports whether the domain belongs to a mailbox provider, so that it says
// nothing about a company.
func (s *service) isPersonalEmail(domain string) bool {
	if mailBrand(domain) != "" {
		return true
	}
	for rest, more := domain, true; more; _, rest, more = strings.Cut(rest, ".") {
		if mailDomains[rest] {
			return true
		}
	}
	return false
}

// classifyEmailDomain extracts the domain and reports whether onboarding should use
// an email-keyed organization. Domain matching requires a company classification.
func (s *service) classifyEmailDomain(ctx context.Context, email string) (usesPersonalOrg bool, domain string) {
	email = cleanEmail(email)
	emailTypeResp, err := s.IdentifyEmailType(ctx, &requests.IdentifyEmailTypeRequest{Email: email})
	if err != nil {
		return true, ""
	}
	// Preserve the original domain spelling for existing organization slug lookups.
	if parts := splitEmail(email); len(parts) == 2 {
		domain = parts[1]
	}
	return !emailTypeResp.IsLikelyCompany, domain
}

package db

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const maskMark, passwordParam, kvSep, pairSep = "***", "password", "=", "&"

var (
	urlLikeRe  = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s]+`)
	queryPwRe  = regexp.MustCompile(`(^|[^A-Za-z0-9_])password[ 	]*=[ 	]*('(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"|(?:\\.|[^&\s\\])*)`)
	userinfoRe = regexp.MustCompile(`(://[^:/@\s?#]*:)[^/@\s?#]*(@)`)
	kwEscape   = strings.NewReplacer(`\`, `\\`, `'`, `\'`, " ", `\ `)
)

func MaskDSN(dsn string) string {
	out := userinfoRe.ReplaceAllString(dsn, "${1}"+maskMark+"${2}")
	return maskQueryPassword(out)
}
func maskQueryPassword(s string) string {
	start := strings.IndexByte(s, '?')
	if start < 0 {
		return s
	}
	end := len(s)
	if hash := strings.IndexByte(s[start+1:], '#'); hash >= 0 {
		end = start + 1 + hash
	}
	pairs := strings.Split(s[start+1:end], pairSep)
	for i, pair := range pairs {
		key, _, _ := strings.Cut(pair, kvSep)
		if !isPasswordKey(key) {
			continue
		}
		pairs[i] = key + kvSep + maskMark
	}
	return s[:start+1] + strings.Join(pairs, pairSep) + s[end:]
}

func isPasswordKey(rawKey string) bool {
	if rawKey == passwordParam {
		return true
	}
	decoded, err := url.QueryUnescape(rawKey)
	return err == nil && decoded == passwordParam
}

func MaskError(err error, secrets ...string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	for _, sec := range secrets {
		if sec == "" {
			continue
		}
		for _, form := range secretForms(sec) {
			msg = strings.ReplaceAll(msg, form, maskMark)
		}
	}
	msg = urlLikeRe.ReplaceAllStringFunc(msg, MaskDSN)
	return queryPwRe.ReplaceAllString(msg, "${1}password="+maskMark)
}

func secretForms(sec string) []string {
	forms := []string{sec}
	escaped := []string{url.QueryEscape(sec), url.PathEscape(sec), strings.ReplaceAll(url.QueryEscape(sec), "+", "%20"), kwEscape.Replace(sec)}
	for _, form := range escaped {
		if form != sec && !slices.Contains(forms, form) {
			forms = append(forms, form)
		}
	}
	return forms
}

package tr064

import (
	"crypto/md5" // Required for legacy TR-064 HTTP Digest; not used for integrity verification.
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// Parse one Digest challenge, honoring quoted commas and backslash escaping.
// Unsupported algorithms and qop values fail closed; never fall back to Basic.
func digestFields(challenge string) (map[string]string, error) {
	if len(challenge) < 7 || !strings.EqualFold(challenge[:7], "Digest ") {
		return nil, ErrAuth
	}
	s := strings.TrimSpace(challenge[7:])
	out := map[string]string{}
	for s != "" {
		i := strings.IndexByte(s, '=')
		if i <= 0 {
			return nil, ErrAuth
		}
		k := strings.ToLower(strings.TrimSpace(s[:i]))
		s = strings.TrimSpace(s[i+1:])
		var v string
		if strings.HasPrefix(s, "\"") {
			s = s[1:]
			closed := false
			for len(s) > 0 {
				ch := s[0]
				s = s[1:]
				if ch == '"' {
					closed = true
					break
				}
				if ch == '\\' {
					if s == "" {
						return nil, ErrAuth
					}
					ch = s[0]
					s = s[1:]
				}
				v += string(ch)
			}
			if !closed {
				return nil, ErrAuth
			}
		} else {
			i = strings.IndexByte(s, ',')
			if i < 0 {
				i = len(s)
			}
			v = strings.TrimSpace(s[:i])
			s = s[i:]
		}
		if _, ok := out[k]; ok {
			return nil, ErrAuth
		}
		out[k] = v
		s = strings.TrimSpace(s)
		if s != "" {
			if s[0] != ',' {
				return nil, ErrAuth
			}
			s = strings.TrimSpace(s[1:])
		}
	}
	return out, nil
}

func digestHeader(challenge, method, uri string, c Credentials) (string, error) {
	p, e := digestFields(challenge)
	if e != nil {
		return "", e
	}
	if p["realm"] == "" || p["nonce"] == "" || strings.EqualFold(p["userhash"], "true") {
		return "", ErrAuth
	}
	alg := strings.ToUpper(p["algorithm"])
	if alg == "" {
		alg = "MD5"
	}
	var hash func(string) string
	switch alg {
	case "MD5":
		hash = func(s string) string { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) }
	case "SHA-256":
		hash = func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	default:
		return "", ErrAuth
	}
	qop := ""
	if p["qop"] != "" {
		for _, q := range strings.Split(p["qop"], ",") {
			if strings.TrimSpace(q) == "auth" {
				qop = "auth"
			}
		}
		if qop == "" {
			return "", ErrAuth
		}
	}
	n := make([]byte, 16)
	if _, e = rand.Read(n); e != nil {
		return "", ErrAuth
	}
	cnonce := hex.EncodeToString(n)
	a := hash(c.Username + ":" + p["realm"] + ":" + c.Password)
	b := hash(method + ":" + uri)
	response := hash(a + ":" + p["nonce"] + ":" + b)
	if qop != "" {
		response = hash(a + ":" + p["nonce"] + ":00000001:" + cnonce + ":auth:" + b)
	}
	quote := func(s string) string { return "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(s) + "\"" }
	for _, v := range []string{c.Username, p["realm"], p["nonce"], p["opaque"], uri} {
		if strings.ContainsAny(v, "\r\n\x00") {
			return "", ErrAuth
		}
	}
	header := fmt.Sprintf("Digest username=%s, realm=%s, nonce=%s, uri=%s, algorithm=%s, response=%s", quote(c.Username), quote(p["realm"]), quote(p["nonce"]), quote(uri), alg, quote(response))
	if qop != "" {
		header += ", qop=auth, nc=00000001, cnonce=" + quote(cnonce)
	}
	if p["opaque"] != "" {
		header += ", opaque=" + quote(p["opaque"])
	}
	return header, nil
}

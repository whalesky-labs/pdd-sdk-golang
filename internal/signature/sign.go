// Package signature implements the gateway and message signatures required by PDD.
package signature

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"io"
	"maps"
	"slices"
	"strings"
)

// API signs the exact strings that will be submitted, before adding sign.
func API(secret string, fields map[string]string) string {
	h := md5.New()
	io.WriteString(h, secret)
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		io.WriteString(h, k)
		io.WriteString(h, fields[k])
	}
	io.WriteString(h, secret)
	return strings.ToUpper(hex.EncodeToString(h.Sum(nil)))
}

func Message(clientID, stamp, secret string) string {
	hash := md5.Sum([]byte(clientID + stamp + secret))
	return base64.StdEncoding.EncodeToString([]byte(hex.EncodeToString(hash[:])))
}

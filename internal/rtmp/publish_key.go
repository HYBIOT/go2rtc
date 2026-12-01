package rtmp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// A signed publish key lets a publisher open a stream that no config declares.
//
//	key = <id> "." <sig>
//	sig = the first publishSigLen hex chars of HMAC-SHA256(secret, id)
//
// Whoever holds the secret (the system that enrols cameras) can mint a key for
// any id without telling this process; this process only verifies. The key is
// the stream name, so the RTSP side reads the same name the camera pushed to.
//
// It stays short on purpose: cameras cap the whole push URL (128 chars on the
// Hiview that prompted this), and `rtmp://host:port/` already takes 25-45.
const (
	publishSigLen = 24 // 96 bits
	publishIDMax  = 64
)

// PublishKey returns the key for id, or "" when secret or id cannot make one.
func PublishKey(secret, id string) string {
	if secret == "" || !validPublishID(id) {
		return ""
	}
	return id + "." + publishSig(secret, id)
}

func publishSig(secret, id string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(id))
	return hex.EncodeToString(mac.Sum(nil))[:publishSigLen]
}

func validPublishID(id string) bool {
	if id == "" || len(id) > publishIDMax {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

// validPublishKey reports whether name is a key signed with secret. An empty
// secret verifies nothing: the feature is off, not open.
func validPublishKey(secret, name string) bool {
	if secret == "" {
		return false
	}
	i := strings.LastIndexByte(name, '.')
	if i <= 0 {
		return false
	}
	id, sig := name[:i], name[i+1:]
	if len(sig) != publishSigLen || !validPublishID(id) {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(publishSig(secret, id)))
}

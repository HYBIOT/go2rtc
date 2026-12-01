package rtmp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPublishKeyRoundTrip(t *testing.T) {
	const secret = "s3cret"
	key := PublishKey(secret, "0b6f7c0e9d2a4c51a7f3e1d2c3b4a596")
	require.Len(t, key, 32+1+publishSigLen)
	require.True(t, validPublishKey(secret, key))
}

func TestPublishKeyRefusals(t *testing.T) {
	const secret = "s3cret"
	key := PublishKey(secret, "cam-1")

	// the feature is off, not open, without a secret
	require.False(t, validPublishKey("", key))
	require.Equal(t, "", PublishKey("", "cam-1"))

	require.False(t, validPublishKey("other", key), "signed with another secret")
	require.False(t, validPublishKey(secret, "cam-2"+key[len("cam-1"):]), "signature of another id")
	require.False(t, validPublishKey(secret, key[:len(key)-1]), "short signature")
	require.False(t, validPublishKey(secret, key+"0"), "long signature")
	require.False(t, validPublishKey(secret, strings.ToUpper(key)), "case changed")
	require.False(t, validPublishKey(secret, "cam-1"), "no signature")
	require.False(t, validPublishKey(secret, "."+key[len("cam-1")+1:]), "empty id")
	require.False(t, validPublishKey(secret, ""), "empty")

	// an id is letters, digits, '-' and '_' only: nothing that changes a path or a URL
	for _, id := range []string{"a/b", "a b", "a.b", "a?b", "a#b", "ไทย", strings.Repeat("a", publishIDMax+1)} {
		require.Equal(t, "", PublishKey(secret, id), id)
		require.False(t, validPublishKey(secret, id+"."+publishSig(secret, id)), id)
	}
}

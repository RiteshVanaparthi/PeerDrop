// Package protocolfixtures verifies the shared cross-language golden fixtures
// under packages/protocol/fixtures against PeerDrop v1 normative rules.
package protocolfixtures

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type signalingFixture struct {
	Version int `json:"version"`
	Tokens  struct {
		Valid32   []string `json:"valid32ByteBase64Url"`
		Invalid32 []string `json:"invalid32ByteBase64Url"`
		Valid16   []string `json:"valid16ByteBase64Url"`
		Invalid16 []string `json:"invalid16ByteBase64Url"`
	} `json:"tokens"`
	ErrorCodes []string `json:"errorCodes"`
	CloseCodes struct {
		Allowed           []int `json:"allowed"`
		ForbiddenReserved []int `json:"forbiddenReserved"`
	} `json:"closeCodes"`
	SessionClosedReasons []string `json:"sessionClosedReasons"`
	ValidClientMessages  []struct {
		Name    string          `json:"name"`
		Message json.RawMessage `json:"message"`
	} `json:"validClientMessages"`
	ValidServerMessages []struct {
		Name    string          `json:"name"`
		Message json.RawMessage `json:"message"`
	} `json:"validServerMessages"`
	InvalidClientMessages []struct {
		Name              string `json:"name"`
		Raw               string `json:"raw"`
		ExpectedErrorCode string `json:"expectedErrorCode"`
	} `json:"invalidClientMessages"`
}

type cryptoFixture struct {
	Version          int    `json:"version"`
	CipherSuite      string `json:"cipherSuite"`
	DataChannelLabel string `json:"dataChannelLabel"`
	Labels           struct {
		SafetyCodeBlock string `json:"safetyCodeBlock"`
	} `json:"labels"`
	Vectors struct {
		SHA256EmptyBase64Url string `json:"sha256EmptyBase64Url"`
		SafetyCodeZeroKey    struct {
			KeyHex             string `json:"keyHex"`
			RejectionThreshold uint32 `json:"rejectionThreshold"`
			Expected           string `json:"expected"`
		} `json:"safetyCodeZeroKey"`
		SafetyCodeRejectionSampling struct {
			RejectedUint32Be uint32 `json:"rejectedUint32Be"`
			AcceptedUint32Be uint32 `json:"acceptedUint32Be"`
			ExpectedGroup    string `json:"expectedGroup"`
		} `json:"safetyCodeRejectionSampling"`
	} `json:"vectors"`
}

func readFixture(t *testing.T, name string, out any) {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "packages", "protocol", "fixtures", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}

func isCanonicalBase64URL(token string, wantBytes int) bool {
	if strings.Contains(token, "=") || strings.ContainsAny(token, "+/") {
		return false
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(decoded) != wantBytes {
		return false
	}
	return base64.RawURLEncoding.EncodeToString(decoded) == token
}

func TestSignalingV1FixturesAreConsistent(t *testing.T) {
	t.Parallel()

	var fixture signalingFixture
	readFixture(t, "signaling_v1.json", &fixture)

	if fixture.Version != 1 {
		t.Fatalf("version = %d, want 1", fixture.Version)
	}
	for _, token := range fixture.Tokens.Valid32 {
		if !isCanonicalBase64URL(token, 32) {
			t.Errorf("valid32 token %q is not canonical 32-byte base64url", token)
		}
	}
	for _, token := range fixture.Tokens.Invalid32 {
		if isCanonicalBase64URL(token, 32) {
			t.Errorf("invalid32 token %q unexpectedly passed canonical decoding", token)
		}
	}
	for _, token := range fixture.Tokens.Valid16 {
		if !isCanonicalBase64URL(token, 16) {
			t.Errorf("valid16 token %q is not canonical 16-byte base64url", token)
		}
	}
	for _, token := range fixture.Tokens.Invalid16 {
		if isCanonicalBase64URL(token, 16) {
			t.Errorf("invalid16 token %q unexpectedly passed canonical decoding", token)
		}
	}

	for _, forbidden := range fixture.CloseCodes.ForbiddenReserved {
		if slices.Contains(fixture.CloseCodes.Allowed, forbidden) {
			t.Errorf("reserved RFC 6455 close code %d appears in allowed list", forbidden)
		}
	}
	if slices.Contains(fixture.CloseCodes.Allowed, 1004) {
		t.Error("reserved close code 1004 must never be allowed")
	}
	if slices.Contains(fixture.SessionClosedReasons, "replaced") {
		t.Error("unreachable session.closed reason 'replaced' must not appear in v1")
	}

	for _, valid := range fixture.ValidClientMessages {
		if !json.Valid(valid.Message) {
			t.Errorf("valid client message %q is not valid JSON", valid.Name)
		}
	}
	for _, valid := range fixture.ValidServerMessages {
		if !json.Valid(valid.Message) {
			t.Errorf("valid server message %q is not valid JSON", valid.Name)
		}
	}
	for _, invalid := range fixture.InvalidClientMessages {
		if !slices.Contains(fixture.ErrorCodes, invalid.ExpectedErrorCode) {
			t.Errorf("invalid case %q references unknown error code %q", invalid.Name, invalid.ExpectedErrorCode)
		}
	}
}

func TestCryptoV1FixturesMatchStandardPrimitives(t *testing.T) {
	t.Parallel()

	var fixture cryptoFixture
	readFixture(t, "crypto_v1.json", &fixture)

	if fixture.Version != 1 {
		t.Fatalf("version = %d, want 1", fixture.Version)
	}
	if fixture.CipherSuite != "P256-HKDF-SHA256-AES256GCM" {
		t.Fatalf("unexpected cipherSuite %q", fixture.CipherSuite)
	}
	if fixture.DataChannelLabel != "peerdrop-transfer-v1" {
		t.Fatalf("unexpected dataChannelLabel %q", fixture.DataChannelLabel)
	}

	emptySum := sha256.Sum256(nil)
	gotEmpty := base64.RawURLEncoding.EncodeToString(emptySum[:])
	if gotEmpty != fixture.Vectors.SHA256EmptyBase64Url {
		t.Fatalf("SHA-256(\"\") = %q, want %q", gotEmpty, fixture.Vectors.SHA256EmptyBase64Url)
	}

	key, err := hex.DecodeString(fixture.Vectors.SafetyCodeZeroKey.KeyHex)
	if err != nil || len(key) != 32 {
		t.Fatalf("invalid zero-key vector: len=%d err=%v", len(key), err)
	}
	threshold := fixture.Vectors.SafetyCodeZeroKey.RejectionThreshold
	if threshold != (uint32(0xffffffff)/10000)*10000 {
		t.Fatalf("rejectionThreshold = %d, want %d", threshold, (uint32(0xffffffff)/10000)*10000)
	}

	groups := make([]string, 0, 4)
	for counter := uint32(0); len(groups) < 4; counter++ {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(fixture.Labels.SafetyCodeBlock))
		var counterBytes [4]byte
		binary.BigEndian.PutUint32(counterBytes[:], counter)
		mac.Write(counterBytes[:])
		digest := mac.Sum(nil)
		x := binary.BigEndian.Uint32(digest[:4])
		if x >= threshold {
			continue
		}
		groups = append(groups, fmt.Sprintf("%04d", x%10000))
	}
	if got := strings.Join(groups, " "); got != fixture.Vectors.SafetyCodeZeroKey.Expected {
		t.Fatalf("safety code = %q, want %q", got, fixture.Vectors.SafetyCodeZeroKey.Expected)
	}

	rs := fixture.Vectors.SafetyCodeRejectionSampling
	if rs.RejectedUint32Be < threshold {
		t.Errorf("rejectedUint32Be %d is below threshold %d", rs.RejectedUint32Be, threshold)
	}
	if rs.AcceptedUint32Be >= threshold {
		t.Errorf("acceptedUint32Be %d is not below threshold %d", rs.AcceptedUint32Be, threshold)
	}
	if got := fmt.Sprintf("%04d", rs.AcceptedUint32Be%10000); got != rs.ExpectedGroup {
		t.Errorf("acceptedUint32Be mod 10000 = %q, want %q", got, rs.ExpectedGroup)
	}
}

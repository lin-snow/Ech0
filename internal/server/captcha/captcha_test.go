// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package captcha

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/lin-snow/ech0/internal/setting"
)

// The solver below mirrors @cap.js/widget's legacy path, not gocap's verifier:
// the test proves our mounted surface speaks the browser protocol.
type challengeResponse struct {
	Challenge struct {
		C int `json:"c"`
		S int `json:"s"`
		D int `json:"d"`
	} `json:"challenge"`
	Token   string `json:"token"`
	Expires int64  `json:"expires"`
}

type redeemResponse struct {
	Success bool   `json:"success"`
	Token   string `json:"token"`
}

func TestChallengeRedeemAndSingleUseVerify(t *testing.T) {
	svc, err := New(nil)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	if err := svc.Apply(context.Background(), setting.Captcha{
		Enabled: true, ProtectLogin: true, ProtectRegister: true, Difficulty: 2,
	}); err != nil {
		t.Fatalf("apply: %v", err)
	}

	mux := http.NewServeMux()
	if err := svc.Register(mux); err != nil {
		t.Fatalf("register: %v", err)
	}

	var challenge challengeResponse
	doJSON(t, mux, http.MethodPost, Endpoint+"/challenge", nil, http.StatusOK, &challenge)
	if challenge.Token == "" {
		t.Fatal("challenge token is empty")
	}
	if challenge.Challenge.C != challengeCount || challenge.Challenge.S != saltSize || challenge.Challenge.D != 2 {
		t.Fatalf("unexpected challenge params: %+v", challenge.Challenge)
	}

	solutions := solveLegacy(t, challenge.Token, challenge.Challenge.C, challenge.Challenge.S, challenge.Challenge.D)
	var redeemed redeemResponse
	doJSON(t, mux, http.MethodPost, Endpoint+"/redeem",
		map[string]any{"token": challenge.Token, "solutions": solutions},
		http.StatusOK, &redeemed)
	if !redeemed.Success || redeemed.Token == "" {
		t.Fatalf("redeem failed: %+v", redeemed)
	}

	if err := svc.Verify(redeemed.Token); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := svc.Verify(redeemed.Token); err == nil {
		t.Fatal("verify accepted a consumed token twice")
	}
	if err := svc.Verify("  "); err == nil {
		t.Fatal("verify accepted an empty token")
	}
}

func TestApplyClampsDifficultyAndKeepsSite(t *testing.T) {
	svc, err := New(nil)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	if err := svc.Apply(context.Background(), setting.Captcha{Enabled: true, Difficulty: 99}); err != nil {
		t.Fatalf("apply out of range: %v", err)
	}
	if got := svc.Config(); got.Difficulty != setting.DefaultCaptcha().Difficulty {
		t.Fatalf("config difficulty = %d, want default", got.Difficulty)
	}
	if err := svc.Apply(context.Background(), "not a captcha"); err == nil {
		t.Fatal("apply accepted a foreign value type")
	}

	mux := http.NewServeMux()
	if err := svc.Register(mux); err != nil {
		t.Fatalf("register: %v", err)
	}
	// The site survives reconfiguration: a challenge still renders.
	var challenge challengeResponse
	doJSON(t, mux, http.MethodPost, Endpoint+"/challenge", nil, http.StatusOK, &challenge)
	if challenge.Challenge.D != setting.DefaultCaptcha().Difficulty {
		t.Fatalf("challenge difficulty = %d, want default", challenge.Challenge.D)
	}
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, wantStatus int, dst any) {
	t.Helper()
	var reader *strings.Reader
	if body == nil {
		reader = strings.NewReader("")
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = strings.NewReader(string(raw))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), method, path, reader))
	if rec.Code != wantStatus {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, wantStatus, rec.Body.String())
	}
	if dst != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
			t.Fatalf("decode %s: %v (%s)", path, err, rec.Body.String())
		}
	}
}

func solveLegacy(t *testing.T, token string, count, saltSize, difficulty int) []int {
	t.Helper()
	solutions := make([]int, count)
	for i := range count {
		idx := strconv.Itoa(i + 1)
		salt := legacyPRNG(token+idx, saltSize)
		target := legacyPRNG(token+idx+"d", difficulty)
		for candidate := 0; ; candidate++ {
			sum := sha256.Sum256([]byte(salt + strconv.Itoa(candidate)))
			if strings.HasPrefix(hex.EncodeToString(sum[:]), target) {
				solutions[i] = candidate
				break
			}
		}
	}
	return solutions
}

func legacyPRNG(seed string, length int) string {
	state := fnv1a32(seed)
	out := make([]byte, 0, length+8)
	for len(out) < length {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		out = append(out, []byte(padHex8(state))...)
	}
	return string(out[:length])
}

func fnv1a32(s string) uint32 {
	var hash uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		hash ^= uint32(s[i])
		hash += (hash << 1) + (hash << 4) + (hash << 7) + (hash << 8) + (hash << 24)
	}
	return hash
}

func padHex8(v uint32) string {
	const digits = "0123456789abcdef"
	buf := [8]byte{}
	for i := 7; i >= 0; i-- {
		buf[i] = digits[v&0xF]
		v >>= 4
	}
	return string(buf[:])
}

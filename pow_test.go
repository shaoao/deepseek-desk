package main

import "testing"

func TestPoWMatchesOfficialVector(t *testing.T) {
	got, err := solveTestVector()
	if err != nil {
		t.Fatal(err)
	}
	if got != 58033 {
		t.Fatalf("PoW 答案不符：%d，期望 58033", got)
	}
}

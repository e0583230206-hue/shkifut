package main

import (
	"strings"
	"testing"
)

// Regression: a general message may only attach real uploaded files, by a valid id, at most four of them.
func TestBroadcastFilesValidation(t *testing.T) {
	if _, err := broadcastFilesFrom([]string{"../../etc/passwd"}); err == nil {
		t.Fatal("a path must be refused")
	}
	if _, err := broadcastFilesFrom([]string{strings.Repeat("a", 40), strings.Repeat("a", 40)}); err == nil {
		t.Fatal("the same file twice must be refused")
	}
	five := []string{}
	for i := 0; i < 5; i++ {
		five = append(five, strings.Repeat(string(rune('a'+i)), 40))
	}
	if _, err := broadcastFilesFrom(five); err == nil {
		t.Fatal("more than four files must be refused")
	}
	if _, err := broadcastFilesFrom([]string{strings.Repeat("0", 40)}); err == nil {
		t.Fatal("an id with no uploaded file behind it must be refused")
	}
	if got, err := broadcastFilesFrom(nil); err != nil || len(got) != 0 {
		t.Fatalf("no files is allowed: got %v, %v", got, err)
	}
}

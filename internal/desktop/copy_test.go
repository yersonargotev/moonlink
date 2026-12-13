package desktop_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/yersonargotev/moonlink/internal/desktop"
)

func TestCopyTargetsAreWhatTheTUIsCopyMenuOffers(t *testing.T) {
	s, _ := loaded(t)

	got, err := s.CopyTargets(context.Background(), project("acme/12"), "acme/web#18")
	if err != nil {
		t.Fatal(err)
	}

	want := []desktop.CopyTarget{
		{Label: "URL", Value: "https://github.com/acme/web/issues/18"},
		{Label: "Reference", Value: "acme/web#18"},
		{Label: "Repo", Value: "https://github.com/acme/web"},
		{Label: "Project", Value: "https://github.com/orgs/acme/projects/12"},
		{Label: "PR acme/web#21", Value: "https://github.com/acme/web/pull/21"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CopyTargets = %+v, want %+v", got, want)
	}
}

func TestCopyPutsTheValueOnTheClipboard(t *testing.T) {
	a, sys, _ := healthyMachine(t)
	s := desktop.New(a)

	msg, err := s.Copy(context.Background(), "https://github.com/acme/web/issues/18")
	if err != nil || msg != "Copied https://github.com/acme/web/issues/18" {
		t.Errorf("Copy = %q, %v", msg, err)
	}
	if got := sys.Copied(); !slices.Equal(got, []string{"https://github.com/acme/web/issues/18"}) {
		t.Errorf("clipboard = %v", got)
	}

	sys.FailClipboard(errors.New("pbcopy: not found"))
	if _, err := s.Copy(context.Background(), "x"); err == nil || err.Error() != "could not copy x: pbcopy: not found" {
		t.Errorf("err = %v", err)
	}
}

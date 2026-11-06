package repository_test

import (
	"context"
	"strconv"
	"testing"

	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func TestReferenceLabelsBoundedPermissionsAndMissingIDs(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	r := repository.ReferenceLabels{DB: db}
	id := strconv.FormatInt(f.Category, 10)
	labels, err := r.ForIDs(testutil.SystemContext(), "categories", []string{id, id, "", "0", "999999"})
	if err != nil || len(labels) != 1 || labels[id] != "Coffee" {
		t.Fatalf("labels=%v err=%v", labels, err)
	}
	// Denied reads return before touching DB, including an otherwise valid ID.
	denied, err := (repository.ReferenceLabels{}).ForIDs(context.Background(), "categories", []string{id})
	if err != nil || len(denied) != 0 {
		t.Fatal("reference label leaked without lookup permission")
	}
	if _, err := r.ForIDs(testutil.SystemContext(), "categories", make([]string, 101)); err == nil {
		t.Fatal("unbounded page accepted")
	}
	empty, err := r.ForIDs(testutil.SystemContext(), "brands", []string{""})
	if err != nil || len(empty) != 0 {
		t.Fatal("nullable reference mishandled")
	}
}

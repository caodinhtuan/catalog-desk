package repository_test

import (
	"strconv"
	"testing"

	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func TestListPaginationUsesNumericIDsAndPreservesSearch(t *testing.T) {
	db := testutil.Database(t)
	if _, err := db.Exec(
		"INSERT INTO categories(name) SELECT 'Coffee ' || n FROM generate_series(1,32) n",
	); err != nil {
		t.Fatal(err)
	}
	repo := repository.CategoryRepository{DB: db}
	for page := 1; page <= 2; page++ {
		rows, err := repo.List(testutil.SystemContext(), "Coffee", page, 20)
		if err != nil {
			t.Fatal(err)
		}
		wantLen := 21
		if page == 2 {
			wantLen = 12
		}
		if len(rows) != wantLen {
			t.Fatalf("page %d returned %d rows", page, len(rows))
		}
		for i, row := range rows {
			want := strconv.Itoa(32 - (page-1)*20 - i)
			if strconv.FormatInt(row.ID, 10) != want {
				t.Fatalf("page %d row %d: id=%d want=%s", page, i, row.ID, want)
			}
		}
	}
	rows, err := repo.List(testutil.SystemContext(), "does not exist", 1, 10)
	if err != nil || len(rows) != 0 {
		t.Fatalf("unmatched search: rows=%d err=%v", len(rows), err)
	}
}

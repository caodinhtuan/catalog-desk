package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func TestProductTypedMappingAndTagsRollback(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	ctx := testutil.SystemContext()
	brands := repository.BrandRepository{DB: db}
	brand, err := brands.Save(ctx, model.Brand{Name: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	tags := repository.TagRepository{DB: db}
	tag, err := tags.Save(ctx, model.Tag{Name: "Featured"})
	if err != nil {
		t.Fatal(err)
	}
	repo := repository.ProductRepository{DB: db}
	v, err := repo.Get(ctx, f.Product)
	if err != nil {
		t.Fatal(err)
	}
	assertInitialProductMapping(t, v, f.Category)
	v = updateProductAndTags(t, ctx, repo, v, brand, tag)
	assertInvalidTagWriteRollsBack(t, ctx, repo, v)
	assertProductNullableBrandAndMissingUpdate(t, ctx, repo, v)
}

func assertInitialProductMapping(t *testing.T, v model.Product, categoryID int64) {
	t.Helper()
	if v.BrandID != nil || v.CategoryID != categoryID || v.PriceVND != 120000 || v.CreatedAt == "" || v.UpdatedAt == "" {
		t.Fatalf("bad typed product mapping: %+v", v)
	}
}

func updateProductAndTags(t *testing.T,
	ctx context.Context,
	repo repository.ProductRepository,
	v model.Product,
	brand,
	tag int64) model.Product {
	t.Helper()
	v.BrandID = &brand
	v.Name = "Updated beans"
	v.PriceVND = 123456
	if _, err := repo.Save(ctx, v, []int64{tag, tag}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.BrandID == nil || *got.BrandID != brand || got.Name != v.Name || got.PriceVND != 123456 ||
		got.CreatedAt != v.CreatedAt {
		t.Fatalf("product update lost fields: %+v", got)
	}
	selected, err := repo.Tags(ctx, v.ID)
	if err != nil || len(selected) != 1 {
		t.Fatalf("duplicate tag handling: %v %v", selected, err)
	}
	return got
}

func assertInvalidTagWriteRollsBack(t *testing.T,
	ctx context.Context,
	repo repository.ProductRepository,
	v model.Product) {
	t.Helper()
	v.Name = "Must roll back"
	if _, err := repo.Save(ctx, v, []int64{99999999}); err == nil {
		t.Fatal("invalid tag must fail")
	}
	got, err := repo.Get(ctx, v.ID)
	if err != nil || got.Name != "Updated beans" {
		t.Fatalf("product write escaped rollback: %+v %v", got, err)
	}
	selected, err := repo.Tags(ctx, v.ID)
	if err != nil || len(selected) != 1 || selected[0].Label != "Featured" {
		t.Fatalf("tag replacement escaped rollback: %v %v", selected, err)
	}
}

func assertProductNullableBrandAndMissingUpdate(t *testing.T,
	ctx context.Context,
	repo repository.ProductRepository,
	v model.Product) {
	t.Helper()
	v.BrandID = nil
	if _, err := repo.Save(ctx, v, nil); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, v.ID)
	if err != nil || got.BrandID != nil {
		t.Fatal("nullable brand did not clear", err)
	}
	selected, err := repo.Tags(ctx, v.ID)
	if err != nil || len(selected) != 0 {
		t.Fatal("tags did not clear", err)
	}
	v.ID = 99999999
	if _, err := repo.Save(ctx, v, nil); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing product update: %v", err)
	}
}

func TestCategoryNullableDescriptionAndDelete(t *testing.T) {
	db := testutil.Database(t)
	ctx := testutil.SystemContext()
	repo := repository.CategoryRepository{DB: db}
	id, err := repo.Save(ctx, model.Category{Name: "Nullable"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := repo.Get(ctx, id)
	if err != nil || v.Description != nil || v.CreatedAt == "" {
		t.Fatalf("nullable category: %+v %v", v, err)
	}
	description := "Description"
	v.Description = &description
	if _, err = repo.Save(ctx, v); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, id)
	if err != nil || got.Description == nil || *got.Description != description {
		t.Fatalf("description mapping: %+v %v", got, err)
	}
	if err = repo.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Get(ctx, id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deleted category: %v", err)
	}
	if err = repo.Delete(ctx, id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing category delete: %v", err)
	}
}

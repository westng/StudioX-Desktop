package ui

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestMaterialsScrollLoadsMoreAndPullRefreshes(t *testing.T) {
	for _, layout := range []string{"grid", "list"} {
		t.Run(layout, func(t *testing.T) {
			var appendAttempts atomic.Int32
			app := NewApp(fakeService{search: func(_ context.Context, query MaterialQuery) (MaterialResult, error) {
				if query.Keyword != "片段" || query.PageSize != 50 {
					t.Errorf("unexpected query: %+v", query)
				}
				result := MaterialResult{Page: query.Page, Total: 52, PageSize: query.PageSize}
				start, end := 1, 50
				if query.Page == 2 {
					if appendAttempts.Add(1) == 1 {
						return MaterialResult{}, classifiedTestError{code: "invalid_response"}
					}
					start, end = 50, 51 // One item overlaps the previous batch.
				}
				for i := start; i <= end; i++ {
					id := fmt.Sprint(i)
					result.Items = append(result.Items, Material{ID: id, Name: id + ".txt"})
				}
				return result, nil
			}})
			app.signedIn.Set(true)
			app.materialsLayout.Set(layout)
			app.searchKeyword.Set("片段")
			app.startMaterialSearch()
			tester := ui.NewTester(app.View, 1200, 800)
			defer tester.Close()
			waitUntil(t, tester, 2*time.Second, func() bool {
				return app.materialsPageNumber.Peek() == 1 && app.materialsScroll.MaxY() > 0
			})
			for _, label := range []string{"上一页", "下一页"} {
				if _, ok := tester.Find(label); ok {
					t.Fatalf("unexpected paging button: %s", label)
				}
			}
			app.toggleMaterialSelection("1")
			app.searchKeyword.Set("草稿")
			tester.Frame()
			point := ui.Point{X: 650, Y: 410}
			tester.Scroll(point, 0, 200)
			if app.searchRequest.Peek().Page != 1 || app.materialsScroll.Y() == 0 {
				t.Fatal("ordinary scrolling should move the viewport without fetching")
			}
			tester.Scroll(point, 0, 100000)
			waitUntil(t, tester, 2*time.Second, func() bool {
				return app.materialsError.Peek() != ""
			})
			if len(app.materialsItems.Peek().Items) != 50 || appendAttempts.Load() != 1 {
				t.Fatal("failed append should keep the loaded batch and wait for a retry")
			}
			tester.Scroll(point, 0, 85)
			waitUntil(t, tester, 2*time.Second, func() bool {
				return app.materialsPageNumber.Peek() == 2
			})
			if len(app.materialsItems.Peek().Items) != 51 || app.selectedMaterialIDs.Peek() != "1" || app.materialsScroll.Y() == 0 {
				t.Fatal("append should retain scroll, selection, and distinct materials")
			}
			if _, ok := tester.Find("预览素材：51.txt"); !ok {
				t.Fatal("appended item was not rendered")
			}
			last := app.searchRequest.Peek().Sequence
			tester.Scroll(point, 0, 100000)
			tester.Scroll(point, 0, -100000)
			tester.Scroll(point, 0, -10)
			if app.searchRequest.Peek().Sequence != last || app.materialsScroll.Y() != 0 {
				t.Fatal("scrolling to the end or back to the top should not fetch again")
			}
			tester.Scroll(point, 0, -80)
			waitUntil(t, tester, 2*time.Second, func() bool {
				return app.materialsPageNumber.Peek() == 1 && !app.materialsLoading.Peek()
			})
			if len(app.materialsItems.Peek().Items) != 50 || app.materialsRefreshing.Peek() {
				t.Fatal("refresh should replace previous batches and finish")
			}
			refreshed := app.searchRequest.Peek().Sequence
			tester.Scroll(point, 0, -80)
			if app.searchRequest.Peek().Sequence != refreshed {
				t.Fatal("continuing the same pull should not refresh again")
			}
		})
	}
}

func TestMaterialsAppendFailureAndSupersededRequest(t *testing.T) {
	app := newSignedInTestApp()
	app.startMaterialSearch()
	first := app.materialsItems.Peek()
	app.applyMaterialsOutcome(materialsOutcome{Sequence: app.searchRequest.Peek().Sequence, Items: first, Total: 101})
	app.toggleMaterialSelection("m-2")
	app.loadMoreMaterials()
	second := app.searchRequest.Peek()
	app.loadMoreMaterials()
	if second.Page != 2 || app.searchRequest.Peek() != second {
		t.Fatal("duplicate request at the bottom")
	}
	app.applyMaterialsOutcome(materialsOutcome{Sequence: second.Sequence, Error: "加载失败"})
	if app.materialsPageNumber.Peek() != 1 || len(app.materialsItems.Peek().Items) != 3 || app.selectedMaterialIDs.Peek() != "m-2" {
		t.Fatal("failed append should retain results and selection")
	}
	app.loadMoreMaterials()
	retry := app.searchRequest.Peek()
	if retry.Page != 2 || retry.Sequence == second.Sequence {
		t.Fatal("retry must request the same batch")
	}
	app.searchKeyword.Set("新搜索")
	app.startMaterialSearch()
	app.applyMaterialsOutcome(materialsOutcome{Sequence: retry.Sequence, Items: first, Total: 101})
	if !app.materialsLoading.Peek() || app.searchRequest.Peek().Page != 1 {
		t.Fatal("late response interrupted the new search")
	}
	app.applyMaterialsOutcome(materialsOutcome{Sequence: app.searchRequest.Peek().Sequence, Empty: true})
	if !app.materialsEmpty.Peek() || app.selectedMaterialIDs.Peek() != "" {
		t.Fatal("empty search should clear the old results and selection")
	}
}

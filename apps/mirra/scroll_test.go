package main

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// scroller is the scroll view selector's view sits in, or the one inside it.
func scroller(t *testing.T, app *nsgotest.App, selector string) *nsgotest.View {
	t.Helper()
	found := app.WaitFor(selector, wait)
	for v := found; v != nil; v = v.Parent {
		if v.Kind == nsgotest.KindScroll {
			return v
		}
	}
	var inside func(v *nsgotest.View) *nsgotest.View
	inside = func(v *nsgotest.View) *nsgotest.View {
		for _, c := range v.Children {
			if c.Kind == nsgotest.KindScroll {
				return c
			}
			if s := inside(c); s != nil {
				return s
			}
		}
		return nil
	}
	if s := inside(found); s != nil {
		return s
	}
	t.Fatalf("no scroll view at %s", selector)
	return nil
}

// scroll moves the scroll view at selector and fails if it has nothing to scroll.
func scroll(t *testing.T, app *nsgotest.App, selector string) {
	t.Helper()
	app.WaitFor(selector, wait)
	app.Scroll(selector, 40)
	if at := scroller(t, app, selector).Offset; at == (core.Point{}) {
		t.Fatalf("%s did not scroll", selector)
	}
}

// atStart fails unless the scroll view at selector shows its beginning.
func atStart(t *testing.T, app *nsgotest.App, selector, what string) {
	t.Helper()
	if at := scroller(t, app, selector).Offset; at != (core.Point{}) {
		t.Errorf("%s opens scrolled to %v", what, at)
	}
}

// outfits are n favorites, enough to scroll a grid or a row of them.
func outfits(t *testing.T, n int) string {
	t.Helper()
	var items []Item
	for i := range n {
		items = append(items, Item{Kind: KindCostume, ID: fmt.Sprintf("FAV-%d", i), Group: "春", Title: fmt.Sprintf("favorite %d", i)})
	}
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// startStored runs the app on dir with the favorites kept, in a window of size.
func startStored(t *testing.T, dir string, width, height core.Points) *nsgotest.App {
	t.Helper()
	srv, sites := newServer(t, &fakeAPI{})
	stored := testStorage(srv.URL)
	stored[keyFavorites] = outfits(t, 20)
	return nsgotest.Start(t, App{Client: srv.Client(), Sites: sites, DataDir: dir}.Root,
		nsgotest.Environment(core.Environment{Locale: "en"}), nsgotest.Size(width, height), nsgotest.Storage(stored),
		nsgotest.Secrets(map[string]string{providerByID(providerOpenAI).keyAccount(): "k"}))
}

// TestGalleryFiltersOpenAtTheirStart scrolls a gallery's chips and opens another gallery, whose chips start at the first.
func TestGalleryFiltersOpenAtTheirStart(t *testing.T) {
	desk := startStored(t, t.TempDir(), 1028, 749)
	desk.Press("id:library-costume")
	scroll(t, desk, "id:chip-Spring")
	desk.Press("id:library-background")
	atStart(t, desk, "id:chip-Indoor", "the desktop's background gallery")

	phone := startStored(t, t.TempDir(), 280, 700)
	phone.Press("id:row-costume")
	scroll(t, phone, "id:chip-Spring")
	phone.Press("id:step-background")
	atStart(t, phone, "id:chip-Indoor", "the phone's background gallery")
}

// TestPagesOpenAtTheirStart scrolls the wardrobe and leaves it for its other tabs and the app's other sections.
func TestPagesOpenAtTheirStart(t *testing.T) {
	dir := t.TempDir()
	for i := range 12 {
		w := work{Path: fmt.Sprintf("%s/works/%d.png", dir, i+1), workMeta: workMeta{No: i + 1}}
		if err := (filePictures{}).Write(w.Path, tinyPNG(t)); err != nil {
			t.Fatal(err)
		}
		if err := writeMeta(filePictures{}, w); err != nil {
			t.Fatal(err)
		}
	}
	for name, size := range map[string]core.Size{"desktop": {Width: 1028, Height: 480}, "phone": {Width: 390, Height: 480}} {
		t.Run(name, func(t *testing.T) {
			app := startStored(t, dir, size.Width, size.Height)
			section := func(id, tab string) {
				if name == "desktop" {
					app.Press("id:section-" + id)
				} else {
					app.Press("text:" + tab)
				}
			}
			section("wardrobe", "Wardrobe")
			app.Press("id:closet-favorites")
			scroll(t, app, "label:favorite 0")
			app.Press("id:closet-gallery")
			app.WaitFor(outfitKnit, wait)
			atStart(t, app, outfitKnit, "the outfit gallery")
			app.Press("id:closet-favorites")
			atStart(t, app, "label:favorite 0", "the favorites, opened again,")
			scroll(t, app, "label:favorite 0")
			section("works", "Works")
			atStart(t, app, "label:Open No.12", "Works")
		})
	}
}

// TestAnotherPictureStartsItsOutfitsOver scrolls the outfits to swap to: saving the picture keeps the place, another picture starts at the first.
func TestAnotherPictureStartsItsOutfitsOver(t *testing.T) {
	for name, size := range map[string]core.Size{"desktop": {Width: 1028, Height: 749}, "phone": {Width: 390, Height: 844}} {
		t.Run(name, func(t *testing.T) {
			app := startStored(t, t.TempDir(), size.Width, size.Height)
			app.Press("id:row-pose")
			choose(t, app, poseStand)
			app.Press("id:generate")
			app.WaitFor("id:shot-image", wait)
			scroll(t, app, "id:swap-0")
			app.Press("id:save-to-works")
			app.WaitFor("id:saved", wait)
			if at := scroller(t, app, "id:swap-0").Offset; at == (core.Point{}) {
				t.Error("saving the picture scrolled its outfits back")
			}
			app.Press("id:regenerate")
			app.WaitFor("text:/TRY 2/", wait)
			atStart(t, app, "id:swap-0", "the outfits of the next try")
		})
	}
}

// TestProviderFormShowsItsOwnText types into one provider's fields and chooses another, whose fields show their own text.
func TestProviderFormShowsItsOwnText(t *testing.T) {
	app, _ := start(t, &fakeAPI{}, "")
	app.Press("text:Me")
	app.Press("id:provider")
	app.Press("role:option Azure OpenAI")
	app.WaitFor("text:Deployment name", wait)
	app.Type("id:model", "my-deployment")
	app.Type("id:base-url", "https://azure.example")
	app.Type("id:api-key", "azure-key")
	app.Press("id:provider")
	app.Press("role:option Custom (OpenAI-compatible)")
	app.WaitUntil(wait, func() bool { return !app.Exists("text:Deployment name") })
	if got := app.Find("id:api-key").Text; got != "" {
		t.Errorf("the next provider's key shows %q", got)
	}
	if app.Exists("id:base-url") {
		if got := app.Find("id:base-url").Text; got == "https://azure.example" {
			t.Errorf("the next provider's address shows %q", got)
		}
	}
	app.Press("id:provider")
	app.Press("role:option Azure OpenAI")
	app.WaitFor("text:Deployment name", wait)
	for id, want := range map[string]string{"model": "my-deployment", "base-url": "https://azure.example", "api-key": "azure-key"} {
		if got := app.Find("id:" + id).Text; got != want {
			t.Errorf("%s shows %q, want %q", id, got, want)
		}
	}
}

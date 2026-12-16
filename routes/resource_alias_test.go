package routes

import (
	"testing"

	"simple-api/app/http/controllers"
)

// The channel promise is a Laravel mental model: the camel-case names are the
// same routes as the screaming-case ones, an alias and not a second registry.
func TestResourceAliasesMatchScreamingCaseForms(t *testing.T) {
	engine := newTestEngine()
	engine.Resource("/photos", &controllers.ControllerResources{})
	engine.APIResource("/items", &controllers.ControllerResources{})

	paths := map[string]bool{}
	for _, route := range engine.Routes() {
		paths[route.Method+" "+route.Path] = true
	}

	for _, want := range []string{
		"GET /photos", "GET /photos/create", "POST /photos",
		"GET /photos/:photo", "GET /photos/:photo/edit",
	} {
		if !paths[want] {
			t.Errorf("Resource() is missing %s", want)
		}
	}

	for _, unwanted := range []string{"GET /items/create", "GET /items/:item/edit"} {
		if paths[unwanted] {
			t.Errorf("APIResource() must not register %s", unwanted)
		}
	}
	for _, want := range []string{
		"GET /items", "POST /items", "GET /items/:item",
		"PUT /items/:item", "PATCH /items/:item", "DELETE /items/:item",
	} {
		if !paths[want] {
			t.Errorf("APIResource() is missing %s", want)
		}
	}
}

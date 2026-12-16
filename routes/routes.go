package routes

import (
	"net/http"
	"simple-api/app/http/controllers"
	"strings"

	"github.com/gin-gonic/gin"
)

type Router interface {
	Setup(r *Engine)
}

type Engine struct {
	*gin.Engine
	RouterGroup *RouterGroup
}

func (e *Engine) RESOURCES(uri string, ctr controllers.Resources) {
	registerResourceRoutes(e.Engine, uri, ctr)
}

// API_RESOURCES is like Laravel `apiResource`: no create/edit routes.
func (e *Engine) API_RESOURCES(uri string, ctr controllers.APIResources) {
	registerAPIResourceRoutes(e.Engine, uri, ctr)
}

// Resource is a Laravel-style alias for RESOURCES.
func (e *Engine) Resource(uri string, ctr controllers.Resources) {
	e.RESOURCES(uri, ctr)
}

// APIResource is a Laravel-style alias for API_RESOURCES.
func (e *Engine) APIResource(uri string, ctr controllers.APIResources) {
	e.API_RESOURCES(uri, ctr)
}

func (e *Engine) Group(uri string, handlers ...gin.HandlerFunc) *RouterGroup {
	routeGroup := e.Engine.Group(uri, handlers...)
	return &RouterGroup{RouterGroup: routeGroup}
}

func (e *Engine) Use(handlers ...gin.HandlerFunc) *Engine {
	e.Engine.Use(handlers...)
	return e
}

// MethodNotAllowed answers 405 with the same JSON envelope as 404 when the
// path exists but the verb does not, instead of pretending the route is absent.
func (e *Engine) MethodNotAllowed() {
	e.HandleMethodNotAllowed = true
	e.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": "Method not allowed"})
	})
}

type RouterGroup struct {
	*gin.RouterGroup
}

func (r *RouterGroup) Group(uri string, handlers ...gin.HandlerFunc) *RouterGroup {
	return &RouterGroup{RouterGroup: r.RouterGroup.Group(uri, handlers...)}
}

func (r *RouterGroup) RESOURCES(uri string, ctr controllers.Resources) {
	registerResourceRoutes(r.RouterGroup, uri, ctr)
}

func (r *RouterGroup) API_RESOURCES(uri string, ctr controllers.APIResources) {
	registerAPIResourceRoutes(r.RouterGroup, uri, ctr)
}

func (r *RouterGroup) Resource(uri string, ctr controllers.Resources) {
	r.RESOURCES(uri, ctr)
}

func (r *RouterGroup) APIResource(uri string, ctr controllers.APIResources) {
	r.API_RESOURCES(uri, ctr)
}

func registerResourceRoutes(g gin.IRoutes, uri string, ctr controllers.Resources) {
	parameter := resourceParameter(uri)
	g.GET(uri, ctr.Index)
	g.GET(uri+"/create", ctr.Create)
	g.POST(uri, ctr.Store)
	g.GET(uri+"/:"+parameter, ctr.Show)
	g.GET(uri+"/:"+parameter+"/edit", ctr.Edit)
	g.PUT(uri+"/:"+parameter, ctr.Update)
	g.PATCH(uri+"/:"+parameter, ctr.Update)
	g.DELETE(uri+"/:"+parameter, ctr.Destroy)
}

func registerAPIResourceRoutes(g gin.IRoutes, uri string, ctr controllers.APIResources) {
	parameter := resourceParameter(uri)
	g.GET(uri, ctr.Index)
	g.POST(uri, ctr.Store)
	g.GET(uri+"/:"+parameter, ctr.Show)
	g.PUT(uri+"/:"+parameter, ctr.Update)
	g.PATCH(uri+"/:"+parameter, ctr.Update)
	g.DELETE(uri+"/:"+parameter, ctr.Destroy)
}

func resourceParameter(uri string) string {
	parts := strings.Split(strings.Trim(uri, "/"), "/")
	return singular(parts[len(parts)-1])
}

// singular handles common resource names: cars -> car, categories -> category.
func singular(name string) string {
	switch {
	case strings.HasSuffix(name, "ies"):
		return strings.TrimSuffix(name, "ies") + "y"
	case strings.HasSuffix(name, "ss"):
		return name
	case strings.HasSuffix(name, "s"):
		return strings.TrimSuffix(name, "s")
	default:
		return name
	}
}

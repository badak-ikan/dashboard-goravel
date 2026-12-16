package controllers

import (
	"github.com/goravel/framework/contracts/http"

	"goravel/app/facades"
	"goravel/app/models"
)

type ProductController struct{}

func NewProductController() *ProductController {
	return &ProductController{}
}

func (r *ProductController) Index(ctx http.Context) http.Response {
	var products []models.Product
	if err := facades.Orm().Query().Find(&products); err != nil {
		return ctx.Response().Json(http.StatusInternalServerError, http.Json{"error": err.Error()})
	}
	return ctx.Response().Success().Json(http.Json{"data": products})
}

func (r *ProductController) Store(ctx http.Context) http.Response {
	validator, err := ctx.Request().Validate(map[string]any{
		"name":  "required|max_len:255",
		"price": "required|int|min:0",
		"stock": "required|int|min:0",
	})
	if err != nil {
		return ctx.Response().Json(http.StatusInternalServerError, http.Json{"error": err.Error()})
	}
	if validator.Fails() {
		return ctx.Response().Json(http.StatusUnprocessableEntity, http.Json{"errors": validator.Errors().All()})
	}

	product := models.Product{
		Name:        ctx.Request().Input("name"),
		Description: ctx.Request().Input("description"),
		Price:       ctx.Request().InputInt("price"),
		Stock:       ctx.Request().InputInt("stock"),
	}
	if err := facades.Orm().Query().Create(&product); err != nil {
		return ctx.Response().Json(http.StatusInternalServerError, http.Json{"error": err.Error()})
	}
	return ctx.Response().Success().Json(http.Json{"data": product})
}

func (r *ProductController) Show(ctx http.Context) http.Response {
	var product models.Product
	if err := facades.Orm().Query().Where("id", ctx.Request().Route("id")).First(&product); err != nil || product.ID == 0 {
		return ctx.Response().Json(http.StatusNotFound, http.Json{"error": "produk tidak ditemukan"})
	}
	return ctx.Response().Success().Json(http.Json{"data": product})
}

func (r *ProductController) Update(ctx http.Context) http.Response {
	var product models.Product
	if err := facades.Orm().Query().Where("id", ctx.Request().Route("id")).First(&product); err != nil || product.ID == 0 {
		return ctx.Response().Json(http.StatusNotFound, http.Json{"error": "produk tidak ditemukan"})
	}
	product.Name = ctx.Request().Input("name", product.Name)
	product.Description = ctx.Request().Input("description", product.Description)
	product.Price = ctx.Request().InputInt("price", product.Price)
	product.Stock = ctx.Request().InputInt("stock", product.Stock)
	if err := facades.Orm().Query().Save(&product); err != nil {
		return ctx.Response().Json(http.StatusInternalServerError, http.Json{"error": err.Error()})
	}
	return ctx.Response().Success().Json(http.Json{"data": product})
}

func (r *ProductController) Destroy(ctx http.Context) http.Response {
	if _, err := facades.Orm().Query().Where("id", ctx.Request().Route("id")).Delete(&models.Product{}); err != nil {
		return ctx.Response().Json(http.StatusInternalServerError, http.Json{"error": err.Error()})
	}
	return ctx.Response().Success().Json(http.Json{"message": "produk dihapus"})
}

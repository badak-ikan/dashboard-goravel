package models

import "github.com/goravel/framework/database/orm"

type Product struct {
	orm.Model
	Name        string `json:"name"`
	Description string `json:"description"`
	Price       int    `json:"price"`
	Stock       int    `json:"stock"`
}
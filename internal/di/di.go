//go:build wireinject
// +build wireinject

package di

import "github.com/google/wire"

func InitializeApp() (*Application, func(), error) {
	wire.Build(MainBindingSet)
	return &Application{}, func() {}, nil
}

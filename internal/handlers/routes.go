package handlers

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
)

type TextOutput struct {
	ContentType string `header:"Content-Type"`
	Body        []byte
}

func Text(body string) *TextOutput {
	return &TextOutput{
		ContentType: "text/plain; charset=utf-8",
		Body:        []byte(body),
	}
}

func RouteHealth(api huma.API) {
	ok := func(context.Context, *struct{}) (*TextOutput, error) {
		return Text("ok"), nil
	}
	huma.Get(api, "/livez", ok)
	huma.Get(api, "/readyz", ok)
}

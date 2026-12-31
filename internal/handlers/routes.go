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

// Check reports whether the service can serve requests.
type Check func(context.Context) error

// RouteHealth adds /livez, which only tells that the process runs, and /readyz,
// which fails while ready does.
func RouteHealth(api huma.API, ready Check) {
	ok := func(context.Context, *struct{}) (*TextOutput, error) {
		return Text("ok"), nil
	}
	huma.Get(api, "/livez", ok)
	huma.Get(
		api,
		"/readyz",
		func(ctx context.Context, _ *struct{}) (*TextOutput, error) {
			if err := ready(ctx); err != nil {
				return nil, huma.Error503ServiceUnavailable("not ready")
			}

			return Text("ok"), nil
		},
	)
}

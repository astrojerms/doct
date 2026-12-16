package main

import (
	"context"
	"io"

	"github.com/astrojerms/doct/internal/mcp"
)

func (c command) runMCP(ctx context.Context, in io.Reader, out io.Writer) error {
	if c.reviewID != "" {
		return mcp.RunPresentation(ctx, c.path, c.Author, c.role, c.reviewID, in, out, c.assets...)
	}
	return mcp.Run(ctx, c.path, c.Author, c.role, in, out, c.assets...)
}

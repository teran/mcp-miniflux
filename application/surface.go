package application

import (
	"github.com/sirupsen/logrus"

	"github.com/teran/mcp-miniflux/domain/app"
)

// LogToolSurface logs every registered tool at startup (L10/L05GO) via logrus
// WithFields: one info line per tool with tool, title and always_present:true.
//
// It is placed here (rather than in cmd) because the composition root must not
// import domain/app (go-arch-lint: cmd -> {application, infrastructure} only),
// while the application layer already names app.Tool and logrus is a vendored
// dependency allowed from any layer (depOnAnyVendor). It is a no-op for a nil
// logger or an empty surface.
func LogToolSurface(l *logrus.Logger, tools []app.Tool) {
	if l == nil {
		return
	}
	for _, rt := range tools {
		l.WithFields(logrus.Fields{
			"tool":           rt.Def.Name(),
			"title":          rt.Def.Annotations().Title,
			"always_present": true, // L11: all tools are static
		}).Info("registered tool")
	}
}

//go:build !linux

package webui

func (*Server) PublishUpdateReadiness() error { return nil }
